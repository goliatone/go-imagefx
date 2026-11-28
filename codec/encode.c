#include "native.h"
#include <stdlib.h>
#include <string.h>
#include <stdio.h>
#include <setjmp.h>
#include <jpeglib.h>
#include <zlib-ng.h>

void raster_encoded_free(unsigned char *p){free(p);}
static int distance(unsigned char v){return v<128?v:256-v;}
// Filter order and strict tie handling reproduce Pillow 13's default PNG path.
// No optimizer/average filter; level 6, memory level 9, Z_FILTERED.
unsigned char *raster_png_data(const unsigned char *src,int w,int h,int channels,size_t *length){
 zng_stream z={0};*length=0;
 if(w<1||h<1||(channels!=1&&channels!=3&&channels!=4))return NULL;
 if(zng_deflateInit2(&z,-1,Z_DEFLATED,15,9,Z_FILTERED)!=Z_OK)return NULL;
 size_t row=(size_t)w*channels,n=row+1,capacity=zng_deflateBound(&z,n*h);
 unsigned char *out=malloc(capacity),*buf=malloc(n*3);if(!out||!buf){free(out);free(buf);zng_deflateEnd(&z);return NULL;}
 unsigned char *best=buf,*candidate=buf+n,*previous=buf+2*n;memset(previous,0,n);
 z.next_out=out;z.avail_out=capacity;
 for(int y=0;y<h;y++){
  const unsigned char *in=src+(size_t)y*row;int sum=0;best[0]=0;memcpy(best+1,in,row);
  for(size_t x=0;x<row;x++)sum+=distance(in[x]);
  int filters[3]={2,1,4};
  for(int k=0;k<3 && sum>0;k++){
   int filter=filters[k],score=0;candidate[0]=filter;
   for(size_t x=0;x<row;x++){
    int a=x<(size_t)channels?0:in[x-channels],b=previous[x],c=x<(size_t)channels?0:previous[x-channels],predictor=0;
    if(filter==2)predictor=b;else if(filter==1)predictor=a;else{int pa=abs(b-c),pb=abs(a-c),pc=abs(a+b-2*c);predictor=pa<=pb&&pa<=pc?a:pb<=pc?b:c;}
    unsigned char v=in[x]-predictor;candidate[x+1]=v;score+=distance(v);
   }
   if(score<sum){unsigned char *swap=best;best=candidate;candidate=swap;sum=score;}
  }
  z.next_in=best;z.avail_in=n;
  if(zng_deflate(&z,Z_NO_FLUSH)!=Z_OK){free(out);out=NULL;goto done;}
  memcpy(previous,in,row);
 }
 z.next_in=NULL;z.avail_in=0;
 if(zng_deflate(&z,Z_FINISH)!=Z_STREAM_END){free(out);out=NULL;goto done;}
 *length=z.total_out;
 done:zng_deflateEnd(&z);free(buf);return out;
}
struct encode_error {struct jpeg_error_mgr pub;jmp_buf jump;};
static void fail(j_common_ptr p){longjmp(((struct encode_error*)p->err)->jump,1);}
static void quiet(j_common_ptr p){(void)p;}
unsigned char *raster_jpeg_data(const unsigned char *src,int w,int h,int quality,size_t *length){
 struct jpeg_compress_struct j={0};struct encode_error err;unsigned char *out=NULL;unsigned long size=0;*length=0;
 j.err=jpeg_std_error(&err.pub);err.pub.error_exit=fail;err.pub.output_message=quiet;
 if(setjmp(err.jump)){jpeg_destroy_compress(&j);free(out);return NULL;}
 jpeg_create_compress(&j);jpeg_mem_dest(&j,&out,&size);j.image_width=w;j.image_height=h;j.input_components=3;j.in_color_space=JCS_RGB;
 jpeg_set_defaults(&j);jpeg_set_quality(&j,quality,TRUE);jpeg_start_compress(&j,TRUE);
 while(j.next_scanline<j.image_height){JSAMPROW row=(unsigned char*)src+(size_t)j.next_scanline*w*3;jpeg_write_scanlines(&j,&row,1);}
 jpeg_finish_compress(&j);jpeg_destroy_compress(&j);*length=size;return out;
}
