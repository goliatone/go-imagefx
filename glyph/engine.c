//go:build tinygo

/* Basic-layout metrics follow the Pillow 13 FreeType adapter arithmetic.
 * See LICENSE.pillow. No interpreter state, shared FT face or retained Go pointer. */
#include "config.h"
#include "engine.h"
#include "support.h"

#include "libc/string.h"

#include <ft2build.h>
#include FT_FREETYPE_H
#include FT_GLYPH_H
#include FT_MODULE_H
#include FT_SYSTEM_H
extern unsigned int glyph_alloc(unsigned int);
extern int glyph_check(void);
extern int glyph_output(int,int);
static void* engine_alloc(FT_Memory m,long n){if(n<=0)return NULL;return (void*)(size_t)glyph_alloc((unsigned int)n);}
static void engine_free(FT_Memory m,void*p){}
static void* engine_realloc(FT_Memory m,long old,long n,void*p){void*q=engine_alloc(m,n);if(q&&p)memcpy(q,p,old<n?old:n);return q;}
static struct FT_MemoryRec_ memory={NULL,engine_alloc,engine_free,engine_realloc};
static long lround(double v){return (long)(v>=0?v+0.5:v-0.5);}
static double ceil(double v){long n=(long)v;return n<v?n+1:n;}
#define PIXEL(v) (((v)+32)>>6)
typedef struct{FT_UInt index;FT_Pos advance;} glyph_info;
void glyph_free(glyph_result *r){r->pixels=NULL;}
glyph_result glyph_run(const unsigned char *data,size_t length,const uint32_t *text,int count,double size,int render,double sx,double sy){
 glyph_result out={0};FT_Library library=NULL;FT_Face face=NULL;glyph_info *glyphs=NULL;
 if(FT_New_Library(&memory,&library))goto fail;FT_Add_Default_Modules(library);if(FT_New_Memory_Face(library,data,length,0,&face))goto fail;
 FT_Size_RequestRec request={FT_SIZE_REQUEST_TYPE_NOMINAL,(FT_Long)(size*64),(FT_Long)(size*64),0,0};if(FT_Request_Size(face,&request))goto fail;
 if(count==0)goto done;
 glyphs=(glyph_info*)(size_t)glyph_alloc(count*sizeof(*glyphs));if(!glyphs)goto fail;
 int flags=FT_LOAD_DEFAULT|(render==1?FT_LOAD_TARGET_MONO:0);FT_UInt previous=0;
 for(int i=0;i<count;i++){if(!glyph_check())goto fail;
  glyphs[i].index=FT_Get_Char_Index(face,text[i]);if(FT_Load_Glyph(face,glyphs[i].index,flags))goto fail;
  if(FT_HAS_KERNING(face)&&previous&&glyphs[i].index){FT_Vector delta;if(!FT_Get_Kerning(face,previous,glyphs[i].index,ft_kerning_default,&delta))glyphs[i-1].advance+=PIXEL(delta.x);}
  glyphs[i].advance=face->glyph->metrics.horiAdvance;previous=glyphs[i].index;
 }
 FT_Pos position=0;int xmin=0,xmax=0,ymin=0,ymax=0;
 for(int i=0;i<count;i++){if(!glyph_check())goto fail;
  int px=PIXEL(position);position+=glyphs[i].advance;if(PIXEL(position)>xmax)xmax=PIXEL(position);
  if(FT_Load_Glyph(face,glyphs[i].index,flags))goto fail;
  FT_Glyph glyph;if(FT_Get_Glyph(face->glyph,&glyph))goto fail;FT_BBox box;FT_Glyph_Get_CBox(glyph,FT_GLYPH_BBOX_PIXELS,&box);FT_Done_Glyph(glyph);
  if(box.xMin+px<xmin)xmin=box.xMin+px;if(box.xMax+px>xmax)xmax=box.xMax+px;if(box.yMin<ymin)ymin=box.yMin;if(box.yMax>ymax)ymax=box.yMax;
 }
 int ascender=PIXEL(face->size->metrics.ascender);out.left=xmin;out.top=ascender-ymax;out.right=xmax;out.bottom=ascender-ymin;out.advance=position/64.0;
 if(!render)goto done;
 out.width=xmax-xmin+(int)ceil(sx);out.height=ymax-ymin+(int)ceil(sy);
 if(out.width<0||out.height<0||out.width>32768||out.height>32768||(int64_t)out.width*out.height>40000000)goto fail;
 if(!glyph_output(out.width,out.height))goto fail;
 out.pixels=(unsigned char*)(size_t)glyph_alloc((size_t)out.width*out.height+1);if(!out.pixels)goto fail;
 // Bitmap bearings may differ from outline bounds; the reference uses bitmap
 // bounds for pen origin, retaining the outline bounds for the returned offset.
 position=0;int bitmapX=0,bitmapY=0;
 for(int i=0;i<count;i++){if(!glyph_check())goto fail;if(FT_Load_Glyph(face,glyphs[i].index,flags|FT_LOAD_RENDER))goto fail;int px=PIXEL(position);if(face->glyph->bitmap_left+px<bitmapX)bitmapX=face->glyph->bitmap_left+px;if(face->glyph->bitmap_top>bitmapY)bitmapY=face->glyph->bitmap_top;position+=glyphs[i].advance;}
 position=lround((-bitmapX+sx)*64);FT_Pos py=lround((-bitmapY-sy)*64);
 for(int i=0;i<count;i++){if(!glyph_check())goto fail;
  if(FT_Load_Glyph(face,glyphs[i].index,flags|FT_LOAD_RENDER))goto fail;FT_Bitmap *b=&face->glyph->bitmap;
  int xx=PIXEL(position)+face->glyph->bitmap_left,yy=-(PIXEL(py)+face->glyph->bitmap_top);
  for(unsigned y=0;y<b->rows;y++){if(!glyph_check())goto fail;int dy=yy+y;if(dy<0||dy>=out.height)continue;const unsigned char *row=b->buffer+(size_t)y*b->pitch;
   for(unsigned x=0;x<b->width;x++){if(x%256==0&&!glyph_check())goto fail;int dx=xx+x;if(dx<0||dx>=out.width)continue;unsigned char v=b->pixel_mode==FT_PIXEL_MODE_MONO?((row[x/8]>>(7-x%8))&1)*255:row[x];unsigned char *dest=&out.pixels[(size_t)dy*out.width+dx];if(v){unsigned int blend=(*dest)*(255-v)+128;*dest=v+((blend+(blend>>8))>>8);}}
  }position+=glyphs[i].advance;
 }
 goto done;
 fail:out.error=1;glyph_free(&out);
 done:if(face)FT_Done_Face(face);if(library)FT_Done_Library(library);return out;
}
