/* Upload stats: upl ROM FRAMES FROM_FRAME. Per flip: dirty chunks (of 48) and NES frames the upload took. */
#include <stdio.h>
#include <stdlib.h>
#include "agnes.c"
int main(int c,char**v){
 FILE*f=fopen(v[1],"rb");fseek(f,0,SEEK_END);long n=ftell(f);fseek(f,0,SEEK_SET);uint8_t*rom=malloc(n);fread(rom,1,n,f);
 int frames=atoi(v[2]),from=atoi(v[3]);agnes_t*nes=agnes_make();agnes_load_ines_data(nes,rom,n);
 int prev=0,start=0,pop=0;long flips=0,chunks=0,dur=0,busy=0,full=0;
 for(int fr=1;fr<=frames;fr++){bool nf=false;
  while(!nf){ if(getenv("PACEOFF"))nes->ram[0x724]=0; agnes_tick(nes,&nf);
   int us=nes->ram[0x11];
   if(!prev&&us){pop=0;for(int i=0;i<6;i++)pop+=__builtin_popcount(nes->ram[0xE9+i]);start=fr;}
   if(prev&&!us&&fr>=from){flips++;chunks+=pop;dur+=fr-start+1;if(pop>=47)full++;}
   prev=us;}
  if(fr>=from&&prev)busy++;
 }
 int N=frames-from+1;
 printf("flips/s %.1f  avg dirty chunks %.1f/48 (full-redraw %ld%%)  avg upload %.2f NES frames  upload-busy %.0f%% of frames\n",flips*60.0/N,(double)chunks/flips,100*full/(flips?flips:1),(double)dur/flips,100.0*busy/N);
}
