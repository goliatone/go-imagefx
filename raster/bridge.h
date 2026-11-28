#include <stdint.h>
int raster_run(const unsigned char *src, int w, int h, int channels,
               unsigned char *dst, int ow, int oh, int operation,
               int filter, double *matrix);
int raster_strokes(unsigned char *,int,int,int,const int*,const int*,const int*,const unsigned char*);

int raster_blur(const unsigned char*,unsigned char*,int,int,double);
int raster_draw(unsigned char*,int,int,int,const double*);
int raster_polygon(unsigned char*,int,int,int,const int*,int);
