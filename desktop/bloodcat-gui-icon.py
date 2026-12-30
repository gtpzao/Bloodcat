import struct,sys
from pathlib import Path
def color(x,y):
 body=(x-16)**2+(y-19)**2<=100
 ears=4<=y<=13 and ((6<=x<=14 and y+x>=11) or (18<=x<=26 and y-x>=-21))
 eye=17<=y<=19 and x in (11,21)
 return 0xffffd4dc if eye else 0xffb81732 if body or ears else 0xff16171d
images=[]
for size in (16,32,48,64):
 bitmap=b''.join(struct.pack('<I',color(x*32//size,y*32//size)) for y in range(size-1,-1,-1) for x in range(size))
 mask=b'\0'*(((size+31)//32)*4*size)
 header=struct.pack('<IIIHHIIIIII',40,size,size*2,1,32,0,len(bitmap)+len(mask),0,0,0,0)
 images.append((size,header+bitmap+mask))
off=6+16*len(images); res=struct.pack('<HHH',0,1,len(images))
for size,img in images:
 res+=struct.pack('<BBBBHHII',size,size,0,0,1,32,len(img),off);off+=len(img)
Path(sys.argv[1]).write_bytes(res+b''.join(img for _,img in images))