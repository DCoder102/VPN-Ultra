"""Build the pinned Mieru server with authenticated session endpoints on its private metrics RPC."""
import hashlib,sys,tarfile
from pathlib import Path
src,dest=map(Path,sys.argv[1:3])
if hashlib.sha256(src.read_bytes()).hexdigest()!="a6c90bec2590e23d81540b645099deda814905c0147349a350a74e2bbf937c36":
    sys.exit("Unexpected Mieru archive")
with tarfile.open(src) as f:
    f.extractall(dest,filter="data")
root=dest/"mieru-3.41.0"
def patch(file,old,new):
    p=root/"pkg"/file
    s=p.read_text()
    assert s.count(old)==1,old
    p.write_text(s.replace(old,new),newline="\n")
patch("protocol/underlay_base.go","func (b *baseUnderlay) SessionInfos()", """func (b *baseUnderlay) UltraSources(out map[string]map[string]bool) {
 b.sessionMap.Range(func(_,v any)bool{
 s:=v.(*Session)
 name:=s.UserName()
 if name!="" {
 if out[name]==nil {out[name]=map[string]bool{}}
 out[name][s.RemoteAddr().String()]=true
 }
 return true
 })
}
func (b *baseUnderlay) SessionInfos()""")
patch("protocol/mux.go","func (m *Mux) ExportSessionInfoList()", """func (m *Mux) UltraSources() map[string]map[string]bool {
 m.mu.Lock()
 defer m.mu.Unlock()
 out:=map[string]map[string]bool{}
 for _,u:=range m.underlays{
 if a,ok:=u.(interface{UltraSources(map[string]map[string]bool)});ok{a.UltraSources(out)}
 }
 return out
}
func (m *Mux) ExportSessionInfoList()""")
patch("appctl/server.go","import (",'import (\n "encoding/json"')
patch("appctl/server.go","return &pb.Metrics{Json: proto.String(string(b))}, nil","""if mux:=serverMuxRef.Load();mux!=nil{
 var obj map[string]json.RawMessage
 if err:=json.Unmarshal(b,&obj);err!=nil{return nil,err}
 obj["ultraSources"],err=json.Marshal(mux.UltraSources())
 if err!=nil{return nil,err}
 b,err=json.Marshal(obj)
 if err!=nil{return nil,err}
 }
 return &pb.Metrics{Json: proto.String(string(b))}, nil""")

# Match the panel's pinned text module and use its recorded checksums.
mod=root/"go.mod"
mod.write_text(mod.read_text().replace("go 1.20","go 1.26.0") + "\nreplace golang.org/x/text => golang.org/x/text v0.45.0\n")
lines=(Path(__file__).resolve().parents[1]/"go.sum").read_text().splitlines()
with (root/"go.sum").open("a") as out:
    for line in lines:
        if line.startswith("golang.org/x/text v0.45.0"):
            print(line,file=out)
