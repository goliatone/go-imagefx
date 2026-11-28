#include "Imaging.h"
#include "bridge.h"

/* Descriptors borrow Go byte arrays only during this synchronous invocation.
 * No pointer is retained after return; the C ABI contains no Go pointers in data. */
static Imaging borrowed(unsigned char *bytes, int w, int h, int channels) {
    Imaging im=ImagingNewPrologue(channels==1?IMAGING_MODE_L:IMAGING_MODE_RGBA,w,h);
    if (!im) return NULL;
    for (int y=0;y<h;y++) im->image[y]=(char *)bytes+(size_t)y*w*channels;
    return im;
}
int raster_run(const unsigned char *src, int w, int h, int channels,
               unsigned char *dst, int ow, int oh, int operation,
               int filter, double *matrix) {
    Imaging in = borrowed((unsigned char *)src,w,h,channels);
    Imaging work = NULL, out = NULL, straight = NULL, reduced = NULL;
    if (!in) return 0;
    int opaque = channels == 4 && (operation == 0 || operation == 2 || operation == 3);
    if (opaque) for (size_t i=3;i<(size_t)w*h*4;i+=4) if(src[i]!=255){opaque=0;break;}
    work = channels == 4 && filter != 0 && !opaque
        ? ImagingConvert(NULL,in, IMAGING_MODE_RGBa, NULL, 0) : in;
    if (!work) goto done;
    if ((operation == 0 || operation == 2 || operation == 3) && filter != 0) {
        float box[4] = {0,0,w,h};
        if (operation == 3) for(int i=0;i<4;i++)box[i]=matrix[i];
        if (operation == 2) {
            int fx = (int)((double)w / ow / matrix[0]);
            int fy = (int)((double)h / oh / matrix[0]);
            if (fx<1) fx=1; if(fy<1)fy=1;
            if(fx>1 || fy>1) {
                int ibox[4]={0,0,w,h}; reduced=ImagingReduce(work,fx,fy,ibox);
                if(!reduced) goto done;
                box[2]=(float)((double)w/fx);box[3]=(float)((double)h/fy);
            }
        }
        out = ImagingResample(reduced ? reduced : work,ow,oh,filter,box);
    } else {
        out = ImagingNew(work->mode,ow,oh);
        double a[8] = {0};
        if (operation == 0) { a[0]=(double)w/ow; a[4]=(double)h/oh; }
        else memcpy(a,matrix,6*sizeof(double));
        if (out && ImagingTransform(out,work,0,0,0,ow,oh,a,filter,1) < 0) {
            ImagingDelete(out); out=NULL;
        }
    }
    if (!out) goto done;
    if (channels == 4 && filter != 0) {
        straight = borrowed(dst,ow,oh,channels);
        if (straight && !ImagingConvert(straight,out,IMAGING_MODE_RGBA,NULL,0)) {
            ImagingDelete(straight); straight=NULL;
        }
    } else {
        straight=out;
        memcpy(dst,out->block,(size_t)ow*oh*channels);
    }
done:;
    int ok = straight != NULL;
    if (straight != out) ImagingDelete(straight);
    ImagingDelete(out);
    ImagingDelete(reduced);
    if (work != in) ImagingDelete(work);
    ImagingDelete(in);
    return ok;
}
int raster_strokes(unsigned char *out,int w,int h,int count,const int *points,const int *offsets,const int *radii,const unsigned char *values){
 Imaging im=ImagingNew(IMAGING_MODE_L,w,h);if(!im)return 0;
 for(int i=0;i<count;i++){
  INT32 ink=values[i];int r=radii[i];
  for(int j=offsets[i];j+1<offsets[i+1];j++)if(ImagingDrawWideLine(im,points[2*j],points[2*j+1],points[2*j+2],points[2*j+3],&ink,2*r+1,0,NULL)<0){ImagingDelete(im);return 0;}
  for(int j=offsets[i];j<offsets[i+1];j++)if(ImagingDrawEllipse(im,points[2*j]-r,points[2*j+1]-r,points[2*j]+r,points[2*j+1]+r,&ink,1,1,0)<0){ImagingDelete(im);return 0;}
 }
 memcpy(out,im->block,(size_t)w*h);ImagingDelete(im);return 1;
}

int raster_blur(const unsigned char *src,unsigned char *dst,int w,int h,double radius){
 Imaging in=borrowed((unsigned char*)src,w,h,1),out=borrowed(dst,w,h,1);
 int ok=in&&out&&ImagingGaussianBlur(out,in,radius,radius,3)!=NULL;
 ImagingDelete(in);ImagingDelete(out);return ok;
}
int raster_polygon(unsigned char *dst,int w,int h,int count,const int *points,int ink){
 Imaging im=borrowed(dst,w,h,1);
 if(!im)return 0;
 int result=ImagingDrawPolygon(im,count,(int*)points,&ink,1,1,0,NULL);
 ImagingDelete(im);return result>=0;
}
int raster_draw(unsigned char *dst,int w,int h,int count,const double *marks){
 Imaging out=borrowed(dst,w,h,1);if(!out)return 0;int ok=1;
 for(int i=0;i<count;i++){
  const double *m=marks+7*i;INT32 ink=(int)m[5];int x0=m[1],y0=m[2],x1=m[3],y1=m[4],width=m[6],result;
  if((int)m[0]==0)result=ImagingDrawRectangle(out,x0,y0,x1,y1,&ink,1,1,0);
  else if((int)m[0]==1)result=ImagingDrawEllipse(out,x0,y0,x1,y1,&ink,1,1,0);
  else if(width>1)result=ImagingDrawWideLine(out,x0,y0,x1,y1,&ink,width,0,NULL);
  else {result=ImagingDrawLine(out,x0,y0,x1,y1,&ink,0);if(result>=0)result=ImagingDrawPoint(out,x1,y1,&ink,0);}
  if(result<0){ok=0;break;}
 }
 ImagingDelete(out);return ok;
}
