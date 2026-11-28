#include <stddef.h>
#include <stdint.h>
typedef struct {
 unsigned char *pixels, *profile;
 size_t profile_len;
 int width,height,space,orientation,error;
} raster_decoded;
raster_decoded raster_decode(const unsigned char *,size_t,int);
void raster_decoded_free(raster_decoded *);
int raster_color(unsigned char *,int,int,int,const unsigned char *,size_t);
unsigned char *raster_png_data(const unsigned char *,int,int,int,size_t *);
unsigned char *raster_jpeg_data(const unsigned char *,int,int,int,size_t *);
void raster_encoded_free(unsigned char *);
