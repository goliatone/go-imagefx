#include <stddef.h>
#include <stdint.h>
typedef struct {int left,top,right,bottom,width,height;double advance;unsigned char *pixels;int error;} glyph_result;
glyph_result glyph_run(const unsigned char*,size_t,const uint32_t*,int,double,int,double,double);
void glyph_free(glyph_result*);
