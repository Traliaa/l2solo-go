"""Run extracted CT0 methods from the supplied, pinned ZIP against Go.
No upstream source or map files are written to the project.
"""
from pathlib import Path
import collections
import hashlib
import os
import random
import re
import struct
import subprocess
import sys
import tempfile
import zipfile

ROOT = Path(__file__).resolve().parents[1]
ARCHIVE = Path(sys.argv[1]) if len(sys.argv)>1 else ROOT.parent/'Living-Worlds-source-485ebb43.zip'
DIGEST = '118f51fb69b410ea4eedf9d5fdf05fd706327bd593b8aeb1f2ed480239196eb2'
if hashlib.sha256(ARCHIVE.read_bytes()).hexdigest() != DIGEST:
    sys.exit('Expected Living-Worlds-source-485ebb43.zip with SHA256 '+DIGEST)
archive = zipfile.ZipFile(ARCHIVE)
base = next(n.split('java/org/')[0] for n in archive.namelist() if n.endswith('/geoengine/GeoEngine.java') and '/tests/' not in n)
server = base+'java/org/l2jmobius/gameserver/'
counts = collections.Counter(n[len(base):].split('/')[0] for n in archive.namelist() if n.startswith(base) and n.endswith('.java'))
print('Java source counts',dict(counts),flush=True)

def source(path):
    return archive.read(server+path+'.java').decode('utf-8-sig')

def method(text, signature):
    start = text.index(signature)
    return text[start:text.index('\n\t}',start)+3]

def terrain():
    # Complete L2J region. Exercise one flat, one complex and one multilayer strip.
    data = bytearray()
    for block in range(65536):
        x,y = divmod(block,256)
        x,y=x-128,y-128
        if not 0<=x<5 or not 0<=y<5 or (x+y)%3==0:
            data.extend(struct.pack('<Bh',0,-4000+8*(x%4)))
            continue
        kind=(x+y)%3
        data.append(kind)
        for i in range(64):
            z=-4000+8*((i+x)%8)
            mask=15 if i%5 else i%16
            if kind==2:
                data.extend(struct.pack('<Bh',2,(-2400<<1)|15))
            data.extend(struct.pack('<h',(z<<1)|mask))
    return data

def compare(tmp):
    def write(path,text):
        f=tmp/path
        f.parent.mkdir(parents=True,exist_ok=True)
        f.write_text(text)
    for name in archive.namelist():
        if name.startswith(server+'geoengine/geodata/') and name.endswith('.java'):
            write(Path(name).name,archive.read(name).decode())
    write('GridLineIterator2D.java',source('geoengine/util/GridLineIterator2D'))
    write('GeoEngineConfig.java','''package org.l2jmobius.gameserver.config;
public class GeoEngineConfig {
 public static String GEOEDIT_PATH="";
 public static boolean AVOID_OBSTRUCTED_PATH_NODES=true;
 public static int PATHFINDING=1;
 public static int MAX_POSTFILTER_PASSES=3;
 public static boolean ADVANCED_DIAGONAL_STRATEGY=true;
 public static float LOW_WEIGHT=0.5f,HIGH_WEIGHT=3,MEDIUM_WEIGHT=2,DIAGONAL_WEIGHT=0.707f;
 public static String PATHFIND_BUFFERS="100x6;128x6;192x6;256x4;320x4;384x4;500x2";
}''')
    for name in ('GeoLocation','GeoNode','NodeBuffer','PathFinding'):
        write(name+'.java',source('geoengine/pathfinding/'+name))
    write('World.java','package org.l2jmobius.gameserver.model; public class World {public static int TILE_X_MIN=16,TILE_Y_MIN=10,WORLD_X_MIN=-131072,WORLD_Y_MIN=-262144;}')
    for name in ('BotTraits','ColdProgression','PartyRoomRules','PotionPlanner','BotLook'):
        write(name+'.java',source('livingpop/'+name))
    for name in ('ShotCrafting','ColdSeedPlan'):
        constants=re.findall(r'public static final String (?:MERCHANT|OWNER|ZION) = "[^"]+";',source('livingpop/'+name))
        write(name+'.java','package org.l2jmobius.gameserver.livingpop; class '+name+' {'+' '.join(constants)+'}')
    write('Population.java','''
package org.l2jmobius.gameserver.livingpop;
public class Population {
 public static void main(String[] args) {
  String[] names={"Sateya","aiSateriok","aiSonOfZion","Эльф","Guard"};
  for(int i=0;i<2048;i++){
   long id=i*0x756478987655L*(i%2==0?1:-1);
   String name=i<names.length?names[i]:"Fighter"+i;
   int[] look=BotLook.of(name);
   var p=ColdProgression.resolve(i%82,i*7,i*931,80,l->l*120+200,l->900-l);
   var show=PartyRoomRules.show((i&1)!=0,i%11,(i&2)!=0,(i&4)!=0,(i&8)!=0,(i&16)!=0);
   double potions=PotionPlanner.choose(x->12+x/(1+x),i%13,i%9,i%43);
   System.out.println(id+" "+name+" "+BotTraits.roll(id).toJson()+" "+look[0]+" "+look[1]+" "+look[2]+" "+look[3]+" "+p.level()+" "+p.expIntoLevel()+" "+show.ordinal()+" "+potions);
  }
 }
}
''')
    engine=source('geoengine/GeoEngine')
    methods=['public boolean canMoveToTarget(int fromX','public Location getValidLocation(int x',
             'public boolean checkNearestNsweAntiCornerCut(', 'public boolean checkNearestNswe(',
             'public int getNearestZ(', 'public int getNextLowerZ(', 'public int getNextHigherZ(', 'public boolean isCompletelyBlocked(']
    write('GeoEngine.java','''
package org.l2jmobius.gameserver.geoengine;
import org.l2jmobius.gameserver.geoengine.pathfinding.*;
import java.nio.*;
import java.nio.file.*;
import java.io.*;
import org.l2jmobius.gameserver.geoengine.geodata.*;
import org.l2jmobius.gameserver.geoengine.geodata.regions.Region;
import org.l2jmobius.gameserver.geoengine.util.GridLineIterator2D;
import org.l2jmobius.gameserver.config.GeoEngineConfig;
class GeoUtils {
'''+method(source('util/GeoUtils'),'public static int computeNswe(')+'''
}
public class GeoEngine {
 static final GeoEngine instance=new GeoEngine();
 public static GeoEngine getInstance(){return instance;}
 public boolean hasGeo(int x,int y){return true;}
 record Location(int x,int y,int z){}
 static class DoorData {
  static DoorData getInstance(){return new DoorData();}
  boolean checkIfDoorsBetween(int a,int b,int c,int d,int e,int f,int g,boolean h){return false;}
 }
 static class FenceData {
  static FenceData getInstance(){return new FenceData();}
  boolean checkIfFenceBetween(int... args){return false;}
 }
 IRegion region;
 IRegion getRegion(int x,int y){return region;}
 boolean hasGeoPos(int x,int y){return true;}
 public int getHeight(int x,int y,int z){return getNearestZ(getGeoX(x),getGeoY(y),z);}
'''+ '\n'.join(re.findall(r'private static final int (?:WORLD_MIN_X|WORLD_MIN_Y|HEIGHT_INCREASE_LIMIT|COORDINATE_SCALE|COORDINATE_OFFSET) = .*?;',engine))+'\n'+ '\n'.join(method(engine,s) for s in methods+['public static int '+n+'(' for n in ('getGeoX','getGeoY','getWorldX','getWorldY')])+'''
 public static void main(String[] args)throws Exception{
  GeoEngine o=getInstance();
  o.region=new Region(ByteBuffer.wrap(Files.readAllBytes(Path.of("fixture"))).order(ByteOrder.LITTLE_ENDIAN));
  int count=0;
  try(PrintWriter out=new PrintWriter("paths")){
  for (String line:Files.readAllLines(Path.of("input"))){
   int[] p=java.util.Arrays.stream(line.split(" ")).mapToInt(Integer::parseInt).toArray();
   GeoEngineConfig.AVOID_OBSTRUCTED_PATH_NODES=p[6]==1;
   GeoEngineConfig.PATHFINDING=p[7];
   if(count++<600){
    GeoEngineConfig.AVOID_OBSTRUCTED_PATH_NODES=true;
    GeoEngineConfig.PATHFINDING=1;
    var path=PathFinding.getInstance().findPath(p[0],p[1],p[2],p[3],p[4],p[5],0,p[6]==1);
    out.print(line+" "+(path==null?-1:path.size()));
    if(path!=null)for(var loc:path)out.print(" "+loc.getX()+" "+loc.getY()+" "+loc.getZ());
    out.println();
    GeoEngineConfig.AVOID_OBSTRUCTED_PATH_NODES=p[6]==1;
    GeoEngineConfig.PATHFINDING=p[7];
   }
   boolean pass=o.canMoveToTarget(p[0],p[1],p[2],p[3],p[4],p[5],0);
   Location l=o.getValidLocation(p[0],p[1],p[2],p[3],p[4],p[5],0);
   System.out.println(line+" "+pass+" "+l.x()+" "+l.y()+" "+l.z());
  }
  }
 }
}
''')
    (tmp/'fixture').write_bytes(terrain())
    rng=random.Random(746)
    with (tmp/'input').open('w') as f:
        for i in range(12000):
            x,y=rng.randrange(32,608),rng.randrange(32,608)
            dx,dy=(rng.randrange(-30,31) for _ in range(2))
            if i%3==0:
                dx,dy=rng.randrange(640)-x,rng.randrange(640)-y
            z=rng.choice([-4000,-3992,-3952,-2400,-5100])
            print(x-81920,y+245760,z,x+dx-81920,y+dy+245760,rng.choice([z,-4000,-2400]),i%2,(i//2)%2,file=f)
    # Exercise unmodified onTalk/onEvent methods against a recording Quest API.
    for q in ('Q00001_LettersOfLove','Q00002_WhatWomenWant'):
        path = base+'dist/game/data/scripts/quests/'+q+'/'+q+'.java'
        text = archive.read(path).decode('utf-8-sig')
        write(q+'.java',text[text.index('public class '+q):])
    write('Story.java','''
enum Race { HUMAN, ELF, DARK_ELF }
enum State { CREATED, STARTED, COMPLETED }
record Player(int getLevel, Race getRace) {}
record Npc(int getId) {}
class QuestState {
    int cond, next, take, give, count, item;
    State getState(){ return cond<0?State.COMPLETED:cond>0?State.STARTED:State.CREATED; }
    int getCond(){return cond;}
    void startQuest(){next=1;}
    void setCond(int v,boolean sound){next=v;}
    void exitQuest(boolean repeat,boolean sound){next=-1;}
}
abstract class Quest {
    QuestState st;
    Quest(int id,String name){}
    void registerQuestItems(int... ids){}
    void addStartNpc(int id){}
    void addTalkId(int... ids){}
    QuestState getQuestState(Player p,boolean create){return st;}
    boolean hasQuestItems(Player p,int id){return st.item==id;}
    void takeItems(Player p,int id,int count){st.take=id;}
    void giveItems(Player p,int id,int count){st.give=id;st.count=count;}
    void giveAdena(Player p,int amount,boolean notify){giveItems(p,57,amount);}
    String getNoQuestMsg(Player p){return "noquest";}
    String getAlreadyCompletedMsg(Player p){return "alreadycompleted";}
    abstract String onTalk(Npc n,Player p);
    abstract String onEvent(String e,Npc n,Player p);
}
class Story {
    static void run(int id,int npc,int stage,int level,int race,String event) {
        Quest q=id==1?new Q00001_LettersOfLove():new Q00002_WhatWomenWant();
        QuestState st=q.st=new QuestState();
        st.cond=stage;
        if(stage>0 && id==2)st.item=new int[]{0,1092,1093,1094,689,693}[stage];
        Npc n=new Npc(npc);
        Player p=new Player(level,Race.values()[race]);
        String page=event.equals("-")?q.onTalk(n,p):q.onEvent(event+".htm",n,p);
        System.out.printf("%d %d %d %d %d %s %s %d %d %d %d%n",id,npc,stage,level,race,event,page.replace(".htm",""),st.next,st.take,st.give,st.count);
    }
    public static void main(String[] args) {
        for(int id=1;id<=2;id++){
            int start=id==1?30048:30223;
            for(int race=0;race<3;race++)for(int lvl=1;lvl<=2;lvl++)run(id,start,0,lvl,race,"-");
            run(id,start,-1,2,0,"-");
            for(int npc:id==1?new int[]{30048,30006,30033}:new int[]{30223,30146,30150,30157})
                for(int stage=1;stage<=id+3;stage++)run(id,npc,stage,2,0,"-");
        }
        for(int i=3;i<=6;i++)run(1,30048,0,2,0,"30048-0"+i);
        for(int i:new int[]{3,4,8,9})run(2,30223,i<8?0:3,2,1,"30223-0"+i);
    }
}
''')
    subprocess.run(['javac','-proc:none','-sourcepath','none','-d','.',*sorted(f.name for f in tmp.glob('*.java'))],check=True,cwd=tmp)
    with (tmp/'story').open('w') as out:
        subprocess.run(['java','-cp','.','Story'],cwd=tmp,check=True,stdout=out)
    with (tmp/'expected').open('w') as out:
        subprocess.run(['java','-cp','.','org.l2jmobius.gameserver.geoengine.GeoEngine'],cwd=tmp,check=True,stdout=out)
    with (tmp/'population').open('w') as out:
        subprocess.run(['java','-cp','.','org.l2jmobius.gameserver.livingpop.Population'],cwd=tmp,check=True,stdout=out)
    result = subprocess.run(['go','test','-count=1','-run','^TestLivingWorlds(Geo|Population|Story)$','-v','./internal/interlude','./internal/livingpop'],
                   cwd=ROOT,env={**os.environ,'CT0_REFERENCE':str(tmp)},stdout=subprocess.PIPE,text=True)
    print(result.stdout)
    result.check_returncode()
    if any('--- PASS: TestLivingWorlds'+case not in result.stdout for case in ('Geo','Population','Story')):
        sys.exit('Go parity test did not run')

with tempfile.TemporaryDirectory() as work:
    compare(Path(work))
