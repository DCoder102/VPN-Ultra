#!/usr/bin/env python3
"""Stage private configurations for dedicated services without activating them."""
import argparse
import ipaddress
import json
import os
from pathlib import Path
import re
import secrets
import shutil
import socket
import subprocess
import tempfile
import time

def server_name(value):
    try:
        return str(ipaddress.ip_address(value))
    except ValueError:
        if len(value)>253 or not all(re.fullmatch(r'[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?',part) for part in value.split('.')):
            raise ValueError('Expected a DNS name or IP address')
        return value.lower()

def headscale(host,port,state):
    name=server_name(host)
    authority=f'[{name}]' if ':' in name else name
    # HTTPS terminates at the operator's proxy. The controller is loopback-only.
    return json.dumps(dict(
        server_url=f'https://{authority}',
        listen_addr=f'127.0.0.1:{port}',
        metrics_listen_addr='127.0.0.1:0',grpc_listen_addr='127.0.0.1:0',
        noise=dict(private_key_path=str(state/'noise.key')),
        prefixes=dict(v4='100.64.0.0/10',v6='fd7a:115c:a1e0::/48',allocation='sequential'),
        database=dict(type='sqlite',sqlite=dict(path=str(state/'db.sqlite'))),
        derp=dict(server=dict(enabled=True,region_id=999,region_code='vu',region_name='VPN Ultra',
            verify_clients=True,stun_listen_addr='127.0.0.1:3478',
            private_key_path=str(state/'derp.key'),automatically_add_embedded_derp_region=True),
            urls=[],paths=[],auto_update_enabled=False),
        dns=dict(magic_dns=False,override_local_dns=False),
        unix_socket=str(state/'control.sock'),unix_socket_permission='0700',
        disable_check_updates=True,logtail=dict(enabled=False)),indent=2)

def prepare_nebula(binary,work,etc,network):
    names=('ca.crt','host.crt','host.key')
    existing=[os.path.lexists(etc/name) for name in names]
    if any(existing):
        if not all(existing):
            raise ValueError("Incomplete Nebula identity. Restore missing files first.")
        return
    address=ipaddress.IPv4Interface(network)
    if not address.ip.is_private or address.ip.is_loopback or address.ip in (address.network.network_address,address.network.broadcast_address):
        raise ValueError("Expected private host CIDR")
    authority=etc.parent/'nebula-authority'
    if os.path.lexists(authority) or os.path.lexists(etc/'ca.key'):
        raise ValueError("Existing CA preserved")
    def cert(*args):
        subprocess.run([str(binary/'nebula-cert'),*args],cwd=work,timeout=8,check=True)
    cert('ca','-name','VPN Ultra')
    cert('sign','-name','host','-networks',str(address))
    authority.mkdir(mode=0o700)
    try:
        os.link(work/'ca.key',authority/'ca.key')
        for name in names:
            os.link(work/name,etc/name)
    except OSError:
        for target in [authority/'ca.key',*(etc/name for name in names)]:
            if target.is_file() and target.samefile(work/target.name):
                target.unlink()
        authority.rmdir()
        raise

def nebula(port):
    return json.dumps(dict(
        pki=dict(ca='ca.crt',cert='host.crt',key='host.key'),
        lighthouse=dict(am_lighthouse=True),
        listen=dict(host='0.0.0.0',port=port),
        tun=dict(dev='vu-nebula'),
        firewall=dict(inbound=[],outbound=[])),indent=2)

def validate_admin(work,port,password):
    import pty,select
    master,slave=pty.openpty()
    try:
        p=subprocess.Popen([str(work/'vpncmd'),f'localhost:{port}','/SERVER','/CMD','ServerInfoGet'],
            cwd=work,stdin=slave,stdout=slave,stderr=slave,start_new_session=True)
        try:
            until=time.monotonic()+9
            buf=b''
            sent=False
            while time.monotonic()<until:
                if select.select([master],[],[],.2)[0]:
                    buf+=os.read(master,4096)
                    if b'Password:' in buf and not sent:
                        os.write(master,(password+'\n').encode())
                        sent=True
                    if b'The command completed successfully.' in buf:
                        if not sent:raise RuntimeError('Missing password challenge')
                        return
                elif p.poll() is not None:break
            raise RuntimeError('Could not confirm SoftEther administrator authentication')
        finally:
            p.kill()
            p.wait()
    finally:
        os.close(master)
        os.close(slave)

def softether(binary,work,port):
    # Runs inside PrivateNetwork, never bind bootstrap defaults on the host.
    links=json.loads(subprocess.check_output(['ip','-j','link','show']))
    if os.readlink('/proc/self/ns/net')==os.readlink('/proc/1/ns/net') or any(l['ifname']!='lo' and ('UP' in l['flags'] or l['ifname'] not in {'gre0','gretap0','erspan0','sit0','ip6tnl0','tunl0'}) for l in links):
        raise RuntimeError('SoftEther bootstrap requires a private network')
    subprocess.run(['ip','link','set','lo','up'],check=True)
    for name in ('vpnserver','vpncmd','hamcore.se2'):
        shutil.copy(binary/name,work/name)
    password=secrets.token_hex(24)
    proc=subprocess.Popen([str(work/'vpnserver'),'execsvc'],cwd=work,stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
    try:
        for i in range(60):
            if proc.poll() is not None:
                raise RuntimeError('SoftEther did not start')
            try:
                with socket.create_connection(('127.0.0.1',443),timeout=.25):
                    break
            except OSError:
                time.sleep(.15)
        def cmd(*args):
            subprocess.run([str(work/'vpncmd'),'localhost:443','/SERVER','/PASSWORD:','/CMD',*args],
                cwd=work,timeout=10,check=True,stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
        cmd('OpenVpnEnable','yes','/PORTS:'+str(port))
        # The private input file keeps secrets out of the process list.
        commands=work/'admin.input'
        commands.write_text('ServerPasswordSet '+password+'\nFlush\nexit\n')
        subprocess.run([str(work/'vpncmd'),'localhost:443','/SERVER','/PASSWORD:','/IN:'+str(commands)],
            stdin=subprocess.DEVNULL,cwd=work,timeout=10,check=True,stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
        time.sleep(2)
        validate_admin(work,443,password)
    finally:
        proc.terminate()
        try:proc.wait(8)
        except subprocess.TimeoutExpired:proc.kill();proc.wait()
    data=(work/'vpn_server.config').read_text(encoding='utf-8-sig')
    if not re.search(r'byte HashedPassword \S+',data):
        raise RuntimeError('Unconfirmed administrator password')
    start=data.index('declare ListenerList')
    end=data.index('declare LocalBridgeList',start)
    block=data[start:end]
    block=re.sub(r'declare Listener\d+\s*\{[^{}]*\}', '',block)
    block=block.replace('{','{\n\tdeclare Listener0\n\t{\n\t\tbool Enabled true\n\t\tuint Port '+str(port)+'\n\t}\n',1)
    data=data[:start]+block+data[end:]
    data=data.replace('bool DisableNatTraversal false','bool DisableNatTraversal true').replace('bool UseKeepConnect true','bool UseKeepConnect false')
    data=data.replace('bool Disabled false','bool Disabled true',1)
    return data,password

def main():
    parser=argparse.ArgumentParser()
    parser.add_argument('core',choices=['headscale','softether','nebula'])
    parser.add_argument('port',type=int)
    parser.add_argument('host',nargs='?',default='')
    args=parser.parse_args()
    if os.geteuid()!=0 or not 1024<=args.port<=65535:
        parser.error('Root and an unprivileged listener port are required')
    os.umask(0o077)
    core=args.core
    etc=Path('/etc/vpn-ultra')/core
    state=Path('/var/lib')/('vpn-ultra-'+core)
    binary=Path('/opt/vpn-ultra')/core
    if not (Path('/etc/vpn-ultra/service-owners')/core).is_file() or not binary.is_dir():
        parser.error('Install a dedicated unit first')
    output=etc/{'headscale':'config.yaml','softether':'vpn_server.config','nebula':'nebula.yml'}[core]
    if output.exists() or (state/output.name).exists() or (etc/'listener.port').exists():
        parser.error('Existing configuration preserved')
    with tempfile.TemporaryDirectory(dir=etc) as tmp:
        work=Path(tmp)
        if core=='headscale':
            data=headscale(args.host,args.port,state)
        elif core=='nebula':
            prepare_nebula(binary,work,etc,args.host or '10.77.0.1/24')
            data=nebula(args.port)
            for name in ['ca.crt','host.crt','host.key']:
                file=etc/name
                if not file.is_file() or file.is_symlink() or file.stat().st_uid!=0:
                    parser.error('Provision root-owned ca.crt, host.crt and host.key first')
                shutil.chown(file,group='vu-nebula')
                file.chmod(0o640)
        else:
            data,password=softether(binary,work,args.port)
            if data.count('bool Enabled true')!=1 or 'bool DisableNatTraversal true' not in data or 'bool UseKeepConnect false' not in data:
                raise RuntimeError('Unexpected SoftEther defaults')
            with (etc/'admin-password').open('x') as out:out.write(password+'\n')
        candidate=work/'candidate'
        candidate.write_text(data)
        if core=='nebula':
            subprocess.run([str(binary/'nebula'),'-test','-config',str(candidate)],cwd=etc,stdout=subprocess.DEVNULL,timeout=10,check=True)
        candidate.chmod(0o640)
        shutil.chown(candidate,group='vu-'+core)
        port_file=etc/'listener.port'
        with port_file.open('x') as out:
            out.write(str(args.port))
        try:
            os.link(candidate,output)
        except OSError:
            port_file.unlink()
            raise
    print('Staged',output,'without starting the service')

if __name__=='__main__':
    main()
