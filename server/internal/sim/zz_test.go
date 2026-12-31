package sim
import ("testing";"fmt";"github.com/jackwhelan/voidwright/server/internal/catalog")
func TestZZ(t *testing.T){ one:=catalog.NPCs.RelayOneIn
for _,npc:=range []bool{false,true}{ if npc {catalog.NPCs.RelayOneIn=one}else{catalog.NPCs.RelayOneIn=[]int{1e6,1e6,1e6,1e6,1e6,1e6}}
t.Run("g",func(t *testing.T){ for run:=range 4 { t.Run("",func(t *testing.T){ t.Parallel()
r,err:=Simulate(SimulateOptions{Seed:42077,Players:10,Days:14,FleetSize:20,Run:run}); if err!=nil{t.Fatal(err)}
d:=r.Days; fmt.Printf("npc=%v run=%d supply7=%d supply14=%d colonies=%d research=%d meridian=%.1f drive3=%.1f\n",npc,run,d[6].Supply,d[13].Supply,d[13].Colonies,d[13].Research,r.MeridianHours,r.Drive3Hours)})}})}}
