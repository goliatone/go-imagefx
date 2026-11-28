#include "native.h"
#include <stdlib.h>
#include <string.h>
#include <stdio.h>
#include <setjmp.h>
#include <jpeglib.h>
#include <libheif/heif.h>
#include <webp/decode.h>
#include <lcms2.h>
#include <tiffio.h>

static int size_ok(int w,int h) {return w>0 && h>0 && w<=32768 && h<=32768 && (int64_t)w*h<=40000000;}
static int alloc_pixels(raster_decoded *r,int w,int h) {
 if(!size_ok(w,h)) {r->error=2;return 0;}
 r->width=w;r->height=h;r->pixels=calloc((size_t)w*h,4);
 if(!r->pixels)r->error=3;
 return r->pixels!=NULL;
}
void raster_decoded_free(raster_decoded *r) {free(r->pixels);free(r->profile);memset(r,0,sizeof(*r));}
struct jpeg_error {struct jpeg_error_mgr pub; jmp_buf jump;};
static void jpeg_fail(j_common_ptr p) {longjmp(((struct jpeg_error*)p->err)->jump,1);}
static void jpeg_quiet(j_common_ptr p) {(void)p;}
static void decode_jpeg(const unsigned char *data,size_t len,raster_decoded *r) {
 struct jpeg_decompress_struct j={0}; struct jpeg_error err;
 j.err=jpeg_std_error(&err.pub);err.pub.error_exit=jpeg_fail;err.pub.output_message=jpeg_quiet;
 if(setjmp(err.jump)) {jpeg_destroy_decompress(&j);r->error=1;return;}
 jpeg_create_decompress(&j);jpeg_mem_src(&j,data,len);jpeg_read_header(&j,TRUE);
 if(!size_ok(j.image_width,j.image_height)){jpeg_destroy_decompress(&j);r->error=2;return;}
 int cmyk=j.jpeg_color_space==JCS_CMYK || j.jpeg_color_space==JCS_YCCK;
 j.out_color_space=cmyk?JCS_CMYK:JCS_EXT_RGBA;
 jpeg_start_decompress(&j);
 if(!alloc_pixels(r,j.output_width,j.output_height)){jpeg_destroy_decompress(&j);return;}
 r->space=cmyk?1:0;
 while(j.output_scanline<j.output_height){JSAMPROW row=r->pixels+(size_t)j.output_scanline*r->width*4;jpeg_read_scanlines(&j,&row,1);}
 // Pillow's CMYK;I unpacker complements all four encoded components.
 if(cmyk)for(size_t i=0;i<(size_t)r->width*r->height*4;i++)r->pixels[i]=255-r->pixels[i];
 jpeg_finish_decompress(&j);jpeg_destroy_decompress(&j);
}
static void decode_heif(const unsigned char *data,size_t len,raster_decoded *r) {
 struct heif_context *c=heif_context_alloc();struct heif_image_handle *h=NULL;struct heif_image *im=NULL;
 if(!c){r->error=3;return;}
 struct heif_error e=heif_context_read_from_memory_without_copy(c,data,len,NULL);if(e.code)goto done;
 e=heif_context_get_primary_image_handle(c,&h);if(e.code)goto done;
 if(!size_ok(heif_image_handle_get_width(h),heif_image_handle_get_height(h))){r->error=2;goto done;}
 r->profile_len=heif_image_handle_get_raw_color_profile_size(h);
 if(r->profile_len){if(r->profile_len>16*1024*1024)goto done;r->profile=malloc(r->profile_len);if(!r->profile)goto done;e=heif_image_handle_get_raw_color_profile(h,r->profile);if(e.code)goto done;}
 // libheif applies HEIF container rotation/mirroring during decode. As in the
 // reference loader, do not apply the descriptive EXIF orientation afterward.
 e=heif_decode_image(h,&im,heif_colorspace_RGB,heif_chroma_interleaved_RGBA,NULL);if(e.code)goto done;
 int w=heif_image_get_width(im,heif_channel_interleaved),hh=heif_image_get_height(im,heif_channel_interleaved);
 if(!alloc_pixels(r,w,hh))goto done;
 size_t stride=0;const uint8_t *p=heif_image_get_plane_readonly2(im,heif_channel_interleaved,&stride);
 if(!p || stride<(size_t)w*4)goto done;
 for(int y=0;y<hh;y++)memcpy(r->pixels+(size_t)y*w*4,p+(size_t)y*stride,(size_t)w*4);
 r->error=0;
 if(im)heif_image_release(im);heif_image_handle_release(h);heif_context_free(c);return;
 done: if(!r->error)r->error=1;if(im)heif_image_release(im);if(h)heif_image_handle_release(h);heif_context_free(c);
}
// TIFF's memory client is read-only and local to one invocation.
typedef struct {const unsigned char *data;size_t size,pos;} memfile;
static tmsize_t tif_read(thandle_t h,void *dst,tmsize_t n){memfile *m=(memfile*)h;if(n<0 || m->pos>m->size)return 0;size_t k=(size_t)n;if(k>m->size-m->pos)k=m->size-m->pos;memcpy(dst,m->data+m->pos,k);m->pos+=k;return k;}
static tmsize_t tif_write(thandle_t h,void *p,tmsize_t n){return 0;}
static toff_t tif_seek(thandle_t h,toff_t off,int whence){memfile *m=(memfile*)h;size_t base=whence==SEEK_SET?0:whence==SEEK_CUR?m->pos:m->size;if(off>SIZE_MAX-base)return (toff_t)-1;m->pos=base+off;return m->pos;}
static int tif_close(thandle_t h){return 0;}
static toff_t tif_size(thandle_t h){return ((memfile*)h)->size;}
static int tif_map(thandle_t h,void **b,toff_t *s){return 0;}
static void tif_unmap(thandle_t h,void *b,toff_t s){}

static unsigned int tiff_sample(const unsigned char *row,size_t index,int bits){
 if(bits==16){uint16_t v;memcpy(&v,row+index*2,2);return v;}
 if(bits==8)return row[index];
 size_t bit=index*bits;return (row[bit/8]>>(8-bits-bit%8))&((1<<bits)-1);
}
static int tiff_block(raster_decoded *r,const unsigned char *block,size_t stride,uint32_t x0,uint32_t y0,uint32_t bw,uint32_t bh,int bits,int spp,int photo,int planar,int plane,uint16_t **palette){
 for(uint32_t y=0;y<bh&&y+y0<(uint32_t)r->height;y++)for(uint32_t x=0;x<bw&&x+x0<(uint32_t)r->width;x++){
  const unsigned char *row=block+(size_t)y*stride;unsigned char *d=r->pixels+((size_t)(y+y0)*r->width+x+x0)*4;
  if(planar==1 || plane==0)d[3]=255;
  if(photo==PHOTOMETRIC_RGB||r->space){
   for(int k=planar==1?0:plane;k<(planar==1?spp:plane+1);k++){
    unsigned int v=tiff_sample(row,planar==1?(size_t)x*spp+k:x,bits);if(bits==16)v>>=8;d[k]=v;if(r->space==2&&(k==1||k==2))d[k]^=128;
   }
  }else if(photo==PHOTOMETRIC_PALETTE){unsigned int index=tiff_sample(row,x,bits);for(int k=0;k<3;k++)d[k]=palette[k][index]>>8;}
  else if(photo==PHOTOMETRIC_MINISBLACK||photo==PHOTOMETRIC_MINISWHITE){
   if(planar==1||plane==0){unsigned int v=tiff_sample(row,planar==1?(size_t)x*spp:x,bits);if(photo==PHOTOMETRIC_MINISWHITE)v=((1u<<bits)-1)-v;if(bits<8)v=v*255/((1u<<bits)-1);if(v>255)v=255;d[0]=d[1]=d[2]=v;}
   if(spp==2 && (planar==1||plane==1)){unsigned int v=tiff_sample(row,planar==1?(size_t)x*2+1:x,bits);d[3]=bits==16?v>>8:v;}
  }else return 0;
 }
 return 1;
}
static void decode_tiff(const unsigned char *data,size_t len,raster_decoded *r){
 memfile m={data,len,0};TIFF *t=TIFFClientOpen("memory","rm",&m,tif_read,tif_write,tif_seek,tif_close,tif_size,tif_map,tif_unmap);if(!t){r->error=1;return;}
 uint32_t w=0,h=0;uint16_t bits=1,spp=1,photo=0,planar=1,orientation=1;unsigned char *buffer=NULL;
 TIFFGetField(t,TIFFTAG_IMAGEWIDTH,&w);TIFFGetField(t,TIFFTAG_IMAGELENGTH,&h);
 TIFFGetFieldDefaulted(t,TIFFTAG_BITSPERSAMPLE,&bits);TIFFGetFieldDefaulted(t,TIFFTAG_SAMPLESPERPIXEL,&spp);TIFFGetFieldDefaulted(t,TIFFTAG_PHOTOMETRIC,&photo);TIFFGetFieldDefaulted(t,TIFFTAG_PLANARCONFIG,&planar);TIFFGetFieldDefaulted(t,TIFFTAG_ORIENTATION,&orientation);r->orientation=orientation;
 if(!alloc_pixels(r,w,h))goto done;
 uint32_t plen=0;void *profile=NULL;
 if(TIFFGetField(t,TIFFTAG_ICCPROFILE,&plen,&profile) && plen){if(plen>16*1024*1024)goto fail;r->profile=malloc(plen);if(!r->profile)goto fail;memcpy(r->profile,profile,plen);r->profile_len=plen;}
 r->space=photo==PHOTOMETRIC_SEPARATED?1:photo==PHOTOMETRIC_CIELAB?2:0;
 if(photo==PHOTOMETRIC_YCBCR){
  // Let libtiff perform the same YCbCr unpacking as the reference. Orientation
  // remains a separate step, shared with every other codec.
  TIFFSetField(t,TIFFTAG_ORIENTATION,ORIENTATION_TOPLEFT);
  uint32_t *pixels=malloc((size_t)w*h*4);if(!pixels)goto fail;
  if(!TIFFReadRGBAImageOriented(t,w,h,pixels,ORIENTATION_TOPLEFT,0)){free(pixels);goto fail;}
  for(size_t i=0;i<(size_t)w*h;i++){uint32_t v=pixels[i];r->pixels[4*i]=TIFFGetR(v);r->pixels[4*i+1]=TIFFGetG(v);r->pixels[4*i+2]=TIFFGetB(v);r->pixels[4*i+3]=255;}
  free(pixels);r->error=0;goto done;
 }

 if((planar!=1&&planar!=2)||(bits!=1&&bits!=2&&bits!=4&&bits!=8&&bits!=16)||spp<1||spp>4)goto fail;
 if((photo==PHOTOMETRIC_RGB&&((bits!=8&&bits!=16)||spp<3))||(r->space&&(bits!=8||spp!=(r->space==1?4:3))))goto fail;
 uint16_t *palette[3]={NULL,NULL,NULL};if(photo==PHOTOMETRIC_PALETTE&&(!TIFFGetField(t,TIFFTAG_COLORMAP,&palette[0],&palette[1],&palette[2])||bits>8))goto fail;
 if(TIFFIsTiled(t)){
  uint32_t tw=0,th=0;TIFFGetField(t,TIFFTAG_TILEWIDTH,&tw);TIFFGetField(t,TIFFTAG_TILELENGTH,&th);tmsize_t size=TIFFTileSize(t),stride=TIFFTileRowSize(t);
  if(!tw||!th||size<=0||stride<=0||(uint64_t)size>256*1024*1024)goto fail;buffer=malloc(size);if(!buffer)goto fail;
  for(int p=0;p<(planar==1?1:spp);p++)for(uint32_t y=0;y<h;y+=th)for(uint32_t x=0;x<w;x+=tw){if(TIFFReadTile(t,buffer,x,y,0,p)<0||!tiff_block(r,buffer,stride,x,y,tw,th,bits,spp,photo,planar,p,palette))goto fail;}
 }else{
  tmsize_t stride=TIFFScanlineSize(t);if(stride<=0||(uint64_t)stride>256*1024*1024)goto fail;buffer=malloc(stride);if(!buffer)goto fail;
  for(int p=0;p<(planar==1?1:spp);p++)for(uint32_t y=0;y<h;y++){if(TIFFReadScanline(t,buffer,y,p)<0||!tiff_block(r,buffer,stride,0,y,w,1,bits,spp,photo,planar,p,palette))goto fail;}
 }
 // Associated alpha is unpacked to straight RGB by the reference decoder.
 if(photo==PHOTOMETRIC_RGB&&spp==4){uint16_t count=0,*extra=NULL;TIFFGetFieldDefaulted(t,TIFFTAG_EXTRASAMPLES,&count,&extra);if(count>=1&&(extra[0]==EXTRASAMPLE_UNSPECIFIED||extra[0]==EXTRASAMPLE_ASSOCALPHA)){
  for(size_t i=0;i<(size_t)w*h*4;i+=4){unsigned int a=r->pixels[i+3];if(a!=0&&a!=255)for(int k=0;k<3;k++){unsigned int v=255*r->pixels[i+k]/a;r->pixels[i+k]=v>255?255:v;}}
 }}
 r->error=0;goto done;
 fail:r->error=1;
 done:free(buffer);TIFFClose(t);
}
raster_decoded raster_decode(const unsigned char *data,size_t len,int format){
 raster_decoded r={0};r.orientation=1;
 if(format==1)decode_jpeg(data,len,&r);
 else if(format==2)decode_heif(data,len,&r);
 else if(format==3){int w,h;if(!WebPGetInfo(data,len,&w,&h))r.error=1;else if(alloc_pixels(&r,w,h) && !WebPDecodeRGBAInto(data,len,r.pixels,(size_t)w*h*4,w*4))r.error=1;}
 else if(format==4)decode_tiff(data,len,&r);else r.error=1;
 return r;
}
int raster_color(unsigned char *pixels,int w,int h,int space,const unsigned char *profile,size_t plen){
 if(!size_ok(w,h))return 0;
 if(plen){
  cmsContext c=cmsCreateContext(NULL,NULL);if(!c)return 0;
  cmsHPROFILE source=cmsOpenProfileFromMemTHR(c,profile,plen),target=cmsCreate_sRGBProfileTHR(c);
  cmsUInt32Number format=space==1?TYPE_CMYK_8:space==2?(COLORSPACE_SH(PT_LabV2)|CHANNELS_SH(3)|BYTES_SH(1)|EXTRA_SH(1)):TYPE_RGBA_8;
  cmsHTRANSFORM tx=source&&target?cmsCreateTransformTHR(c,source,format,target,TYPE_RGBA_8,INTENT_PERCEPTUAL,0):NULL;
  if(!tx){if(source)cmsCloseProfile(source);if(target)cmsCloseProfile(target);cmsDeleteContext(c);return 0;}
  // Transform RGB independently; restore alpha exactly as the reference does.
  unsigned char *row=malloc((size_t)w*4);if(!row){cmsDeleteTransform(tx);cmsCloseProfile(source);cmsCloseProfile(target);cmsDeleteContext(c);return 0;}
  for(int y=0;y<h;y++){unsigned char *p=pixels+(size_t)y*w*4;cmsDoTransform(tx,p,row,w);for(int x=0;x<w;x++){memcpy(p+4*x,row+4*x,3);if(space)p[4*x+3]=255;}}
  free(row);cmsDeleteTransform(tx);cmsCloseProfile(source);cmsCloseProfile(target);cmsDeleteContext(c);return 1;
 }
 if(space==2)return 0;
 if(space==1)for(size_t i=0;i<(size_t)w*h*4;i+=4){int k=255-pixels[i+3];for(int j=0;j<3;j++){int t=(255-pixels[i+j])*k+128;pixels[i+j]=((t>>8)+t)>>8;}pixels[i+3]=255;}
 return 1;
}
