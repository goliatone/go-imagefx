#include <stddef.h>
#include <stdint.h>
typedef struct {int left,top,right,bottom,width,height;double advance;unsigned char *pixels;int error;} text_result;
text_result text_run(const unsigned char*,size_t,const uint32_t*,int,double,int,double,double);
void text_free(text_result*);
