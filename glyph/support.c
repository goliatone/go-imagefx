//go:build tinygo

#include "config.h"
#include "libc/string.h"
#include "support.h"
#include <ft2build.h>
#include FT_FREETYPE_H
#include FT_SYSTEM_H
#include FT_ERRORS_H
// Only in-memory fonts are admitted. No host file or environment capabilities.
FT_Error FT_Stream_Open(FT_Stream stream,const char* path){return FT_Err_Cannot_Open_Resource;}
char *getenv(const char*s){return NULL;}
long strtol(const char*s,char**end,int base){long v=0;int sign=1;while(*s==' '||*s=='\t')s++;if(*s=='-'){sign=-1;s++;}else if(*s=='+')s++;while(*s>='0'&&*s<='9'){v=v*base+(*s++-'0');}if(end)*end=(char*)s;return sign*v;}
// In-place heapsort keeps untrusted font tables bounded without recursion/scratch.
static void swap(unsigned char*a,unsigned char*b,size_t n){while(n--){unsigned char c=*a;*a++=*b;*b++=c;}}
static void sift(unsigned char*b,size_t root,size_t count,size_t size,int(*cmp)(const void*,const void*)){
 while(root<count/2){size_t child=root*2+1;if(child+1<count&&cmp(b+child*size,b+(child+1)*size)<0)child++;if(cmp(b+root*size,b+child*size)>=0)return;swap(b+root*size,b+child*size,size);root=child;}
}
void qsort(void*base,size_t count,size_t size,int(*cmp)(const void*,const void*)) {unsigned char*b=base;for(size_t i=count/2;i>0;i--)sift(b,i-1,count,size,cmp);for(size_t i=count;i>1;i--){swap(b,b+(i-1)*size,size);sift(b,0,i-1,size,cmp);}}
size_t strlen(const char*s){size_t n=0;while(s[n])n++;return n;}
int strcmp(const char*a,const char*b){while(*a&&*a==*b){a++;b++;}return (unsigned char)*a-(unsigned char)*b;}
int strncmp(const char*a,const char*b,size_t n){while(n&&*a&&*a==*b){a++;b++;n--;}return n?(unsigned char)*a-(unsigned char)*b:0;}
char*strncpy(char*d,const char*s,size_t n){char*p=d;while(n&&*s){*d++=*s++;n--;}while(n--)*d++=0;return p;}
char*strcpy(char*d,const char*s){char*p=d;while((*d++=*s++)){}return p;}
char*strcat(char*d,const char*s){strcpy(d+strlen(d),s);return d;}
char*strrchr(const char*s,int c){const char*p=NULL;do{if(*s==(char)c)p=s;}while(*s++);return (char*)p;}
char*strstr(const char*s,const char*t){size_t n=strlen(t);for(;*s;s++)if(!strncmp(s,t,n))return (char*)s;return n?NULL:(char*)s;}
void*memchr(const void*v,int c,size_t n){const unsigned char*p=v;while(n--){if(*p==(unsigned char)c)return(void*)p;p++;}return NULL;}
int memcmp(const void*a,const void*b,size_t n){const unsigned char*x=a,*y=b;while(n--){if(*x!=*y)return *x-*y;x++;y++;}return 0;}

size_t wcslen(const int*s){size_t n=0;while(s[n])n++;return n;}
