import { useState } from 'react';
import { Alert, Button, Flex, Input, Modal, Popconfirm, Select, Typography } from 'antd';
import { HttpUtil } from '@/utils';
import { withBasePath } from '@/api/http-init';

type Device={id:string; Device:string; Network:string; Seen:number; Up:number; Down:number; IP:string};
export function DeviceMeters({email,fa}:{email:string;fa:boolean}){
 const [open,setOpen]=useState(false);
 const [network,setNetwork]=useState('nebula');
 const [device,setDevice]=useState('');
 const [rows,setRows]=useState<Device[]>([]);
 const [busy,setBusy]=useState(false);
 const [failed,setFailed]=useState(false);
 const [config,setConfig]=useState('');
 const title=fa?'سنجش مصرف دستگاه‌ها':'Device meters';
 async function run(action:string,id=''){
  setFailed(false); setBusy(true);
  try{
   const url='/panel/api/ultra/devices';
   if(action!=='list'){
    const result=await HttpUtil.post<{token:string;id:string}>(url,{action,email,id,network,device});
    if(!result.success)throw Error();
    if(action==='add'&&result.obj){
     setConfig(JSON.stringify({id:result.obj.id,token:result.obj.token,url:new URL(withBasePath('/device-meter/v1'),location.origin).href,interface:network==='nebula'?'nebula0':'tailscale0'},null,2));
     setDevice('');
    }else setConfig('');
   }
   const list=await HttpUtil.post<Device[]>(url,{action:'list',email});
   if(!list.success)throw Error();
   setRows(list.obj??[]);
  }catch{setFailed(true)}finally{setBusy(false)}
 }
 return <>
 <Button onClick={()=>{setOpen(true);void run('list')}}>{title}</Button>
 <Modal open={open} title={title} footer={null} onCancel={()=>{setOpen(false);setConfig('')}} closable={!busy} maskClosable={!busy} keyboard={!busy}>
 <Flex vertical gap={12}>
 <Typography.Text>{fa?'هر دستگاه لینوکسی به یک عامل و رابط شبکهٔ اختصاصی نیاز دارد.':'Use one Linux agent per dedicated mesh interface.'}</Typography.Text>
 <Flex wrap="wrap" gap={8}>
 <Select value={network} onChange={setNetwork} options={[{value:'nebula',label:'Nebula'},{value:'headscale',label:'Headscale'}]}/>
 <Input style={{flex:1,minWidth:125}} placeholder={fa?'نام دستگاه':'Device name'} maxLength={70} value={device} onChange={e=>setDevice(e.target.value)}/>
 <Button type="primary" loading={busy} disabled={!device.trim()||!!config} onClick={()=>void run('add')}>{fa?'ثبت':'Enroll'}</Button>
 </Flex>
 {failed&&<Alert type="error" message={fa?'درخواست ناموفق بود. اتصال HTTPS را بررسی کنید.':'Request failed. Check HTTPS.'}/>}
 {config&&<><Alert type="warning" message={fa?'تنظیمات محرمانه فقط همین‌بار قابل کپی است. نام رابط را بررسی کنید.':'Copy this private configuration now. Check the interface name.'}/><Typography.Paragraph copyable dir="ltr"><pre>{config}</pre></Typography.Paragraph><Button onClick={()=>setConfig('')}>{fa?'ذخیره کردم':'Saved'}</Button></>}
 {rows.map(r=><Flex key={r.id} justify="space-between" align="center" gap={8}>
 <div><strong>{r.Device}</strong> · {r.Network}<br/><Typography.Text type="secondary">{r.IP||'—'} · {((r.Up+r.Down)/1048576).toFixed(2)} MiB · {r.Seen*1000>Date.now()-15000?(fa?'فعال':'Active'):(fa?'بدون مجوز فعال':'No active lease')}</Typography.Text></div>
 <Popconfirm title={fa?'مجوز دستگاه لغو شود؟':'Revoke this device?'} onConfirm={()=>run('remove',r.id)}><Button danger disabled={busy}>{fa?'لغو':'Revoke'}</Button></Popconfirm>
 </Flex>)}
 <Button disabled={busy} onClick={()=>void run('list')}>{fa?'تازه‌سازی':'Refresh'}</Button>
 </Flex></Modal></>
}
