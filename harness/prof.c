/* Cycle profiler: prof ROM FRAMES FROM_FRAME LBL  -> cycles per label (nearest preceding), sorted. */
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include "agnes.c"
typedef struct { int a; char n[48]; } L; static L ls[8000]; static int nl;
static int cmp(const void*x,const void*y){return ((L*)x)->a-((L*)y)->a;}
static uint64_t cyc[8001],hp[65536]; 
static int lookup(int pc){int lo=0,hi=nl-1,r=-1;while(lo<=hi){int m=(lo+hi)/2;if(ls[m].a<=pc){r=m;lo=m+1;}else hi=m-1;}return r;}
int main(int argc,char**argv){
 FILE*f=fopen(argv[1],"rb");fseek(f,0,SEEK_END);long n=ftell(f);fseek(f,0,SEEK_SET);uint8_t*rom=malloc(n);fread(rom,1,n,f);fclose(f);
 int frames=atoi(argv[2]),from=atoi(argv[3]);
 FILE*g=fopen(argv[4],"r");char b[256];while(fgets(b,256,g)){int a;char nm[64];if(sscanf(b,"al %x .%63s",&a,nm)==2&&a>=0x8000&&nm[0]!=0x40&&nl<8000){ls[nl].a=a;snprintf(ls[nl].n,48,"%s",nm);nl++;}}
 qsort(ls,nl,sizeof(L),cmp);
 agnes_t*nes=agnes_make();agnes_load_ines_data(nes,rom,n);
 uint64_t total=0,stall=0;int buttons=0;
 for(int fr=1;fr<=frames;fr++){bool nf=false;
  while(!nf){int pc=nes->cpu.pc; if(pc>=0xA000&&pc<0xC000)pc-=0x2000;uint64_t c0=nes->cpu.cycles;bool st=nes->cpu.stall>0;
   if(getenv("PACEOFF"))nes->ram[0x724]=0; if(!agnes_tick(nes,&nf))return 1;
   if(fr>=from){uint64_t d=nes->cpu.cycles-c0; total+=d; if(st)stall+=d; else {int i=lookup(pc); cyc[i<0?nl:i]+=d; if(i>=0&&0)hp[pc]+=d;}}}
 }
 printf("total cpu cycles %llu over %d frames (%.0f/frame, 29780 per NES frame); stall(DMA) %llu\n",(unsigned long long)total,frames-from+1,(double)total/(frames-from+1),(unsigned long long)stall);
for(int k=0;k<5;k++){int bi=0;for(int i=0;i<65536;i++)if(hp[i]>hp[bi])bi=i;printf("pc %04x %llu\n",bi,(unsigned long long)hp[bi]);hp[bi]=0;}
 for(int k=0;k<25;k++){int bi=-1;uint64_t bv=0;for(int i=0;i<=nl;i++)if(cyc[i]>bv){bv=cyc[i];bi=i;}if(bi<0)break;printf("%6.2f%% %s\n",100.0*bv/total,bi==nl?"?":ls[bi].n);cyc[bi]=0;}
}
