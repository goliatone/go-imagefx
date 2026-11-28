/* Basic-layout metrics follow the Pillow 13 FreeType adapter arithmetic.
 * See LICENSE.pillow. No interpreter state, shared FT face or retained Go pointer. */
#include "native.h"
#include <stdlib.h>
#include <string.h>
#include <math.h>
#include <ft2build.h>
#include FT_FREETYPE_H
#include FT_GLYPH_H
#define PIXEL(v) (((v)+32)>>6)
typedef struct{FT_UInt index;FT_Pos advance;} glyph_info;
void text_free(text_result *r){free(r->pixels);r->pixels=NULL;}
text_result text_run(const unsigned char *data,size_t length,const uint32_t *text,int count,double size,int render,double sx,double sy){
 text_result out={0};FT_Library library=NULL;FT_Face face=NULL;glyph_info *glyphs=NULL;
 if(FT_Init_FreeType(&library)||FT_New_Memory_Face(library,data,length,0,&face))goto fail;
 FT_Size_RequestRec request={FT_SIZE_REQUEST_TYPE_NOMINAL,(FT_Long)(size*64),(FT_Long)(size*64),0,0};if(FT_Request_Size(face,&request))goto fail;
 if(count==0)goto done;
 glyphs=calloc(count,sizeof(*glyphs));if(!glyphs)goto fail;
 int flags=FT_LOAD_DEFAULT|(render==1?FT_LOAD_TARGET_MONO:0);FT_UInt previous=0;
 for(int i=0;i<count;i++){
  glyphs[i].index=FT_Get_Char_Index(face,text[i]);if(FT_Load_Glyph(face,glyphs[i].index,flags))goto fail;
  if(FT_HAS_KERNING(face)&&previous&&glyphs[i].index){FT_Vector delta;if(!FT_Get_Kerning(face,previous,glyphs[i].index,ft_kerning_default,&delta))glyphs[i-1].advance+=PIXEL(delta.x);}
  glyphs[i].advance=face->glyph->metrics.horiAdvance;previous=glyphs[i].index;
 }
 FT_Pos position=0;int xmin=0,xmax=0,ymin=0,ymax=0;
 for(int i=0;i<count;i++){
  int px=PIXEL(position);position+=glyphs[i].advance;if(PIXEL(position)>xmax)xmax=PIXEL(position);
  if(FT_Load_Glyph(face,glyphs[i].index,flags))goto fail;
  FT_Glyph glyph;if(FT_Get_Glyph(face->glyph,&glyph))goto fail;FT_BBox box;FT_Glyph_Get_CBox(glyph,FT_GLYPH_BBOX_PIXELS,&box);FT_Done_Glyph(glyph);
  if(box.xMin+px<xmin)xmin=box.xMin+px;if(box.xMax+px>xmax)xmax=box.xMax+px;if(box.yMin<ymin)ymin=box.yMin;if(box.yMax>ymax)ymax=box.yMax;
 }
 int ascender=PIXEL(face->size->metrics.ascender);out.left=xmin;out.top=ascender-ymax;out.right=xmax;out.bottom=ascender-ymin;out.advance=position/64.0;
 if(!render)goto done;
 out.width=xmax-xmin+(int)ceil(sx);out.height=ymax-ymin+(int)ceil(sy);
 if(out.width<0||out.height<0||out.width>32768||out.height>32768||(int64_t)out.width*out.height>40000000)goto fail;
 out.pixels=calloc((size_t)out.width*out.height+1,1);if(!out.pixels)goto fail;
 // Bitmap bearings may differ from outline bounds; the reference uses bitmap
 // bounds for pen origin, retaining the outline bounds for the returned offset.
 position=0;int bitmapX=0,bitmapY=0;
 for(int i=0;i<count;i++){if(FT_Load_Glyph(face,glyphs[i].index,flags|FT_LOAD_RENDER))goto fail;int px=PIXEL(position);if(face->glyph->bitmap_left+px<bitmapX)bitmapX=face->glyph->bitmap_left+px;if(face->glyph->bitmap_top>bitmapY)bitmapY=face->glyph->bitmap_top;position+=glyphs[i].advance;}
 position=lround((-bitmapX+sx)*64);FT_Pos py=lround((-bitmapY-sy)*64);
 for(int i=0;i<count;i++){
  if(FT_Load_Glyph(face,glyphs[i].index,flags|FT_LOAD_RENDER))goto fail;FT_Bitmap *b=&face->glyph->bitmap;
  int xx=PIXEL(position)+face->glyph->bitmap_left,yy=-(PIXEL(py)+face->glyph->bitmap_top);
  for(unsigned y=0;y<b->rows;y++){int dy=yy+y;if(dy<0||dy>=out.height)continue;const unsigned char *row=b->buffer+(size_t)y*b->pitch;
   for(unsigned x=0;x<b->width;x++){int dx=xx+x;if(dx<0||dx>=out.width)continue;unsigned char v=b->pixel_mode==FT_PIXEL_MODE_MONO?((row[x/8]>>(7-x%8))&1)*255:row[x];unsigned char *dest=&out.pixels[(size_t)dy*out.width+dx];if(v){unsigned int blend=(*dest)*(255-v)+128;*dest=v+((blend+(blend>>8))>>8);}}
  }position+=glyphs[i].advance;
 }
 goto done;
 fail:out.error=1;text_free(&out);
 done:free(glyphs);if(face)FT_Done_Face(face);if(library)FT_Done_FreeType(library);return out;
}
