"""Build a multi-resolution .ico with an original Z30 harbor beacon glyph."""
import struct,zlib,math
from pathlib import Path
def seg(x,y,a,b,c,d):
    t=max(0,min(1,((x-a)*(c-a)+(y-b)*(d-b))/((c-a)**2+(d-b)**2)))
    return (x-a-t*(c-a))**2+(y-b-t*(d-b))**2
def color(x,y):
    if math.hypot(max(0,abs(x-.5)-.29),max(0,abs(y-.5)-.29))>.185:return (0,0,0,0)
    base=(16,59,55,255)
    if .16<x<.67 and .29<x*.21+y<.38:base=(57,94,71,255)
    if (x-.62)**2+(y-.32)**2<.08**2:return (248,191,116,255)
    if min(seg(x,y,.58,.45,.52,.72),seg(x,y,.66,.45,.71,.72),seg(x,y,.53,.45,.71,.45))<.015**2:return (244,244,221,255)
    if .15<x<.84 and abs(y-(.78+.023*math.sin((x-.15)*14)))<.019:return (153,222,189,255)
    return base
def chunk(k,b):return struct.pack('>I',len(b))+k+b+struct.pack('>I',zlib.crc32(k+b)&0xffffffff)
bits=[]
for n in (16,24,32,48,64,128,256):
    raw=bytearray()
    for y in range(n):
        raw.append(0)
        for x in range(n):
            cs=[color((x+(i+.5)/3)/n,(y+(j+.5)/3)/n) for i in range(3) for j in range(3)]
            opaque=[c for c in cs if c[3]]
            raw+=bytes([sum(c[i] for c in opaque)//max(1,len(opaque)) for i in range(3)]+[255*len(opaque)//9])
    bits.append((n,b'\x89PNG\r\n\x1a\n'+chunk(b'IHDR',struct.pack('>IIBBBBB',n,n,8,6,0,0,0))+chunk(b'IDAT',zlib.compress(raw,9))+chunk(b'IEND',b'')))
offset=6+16*len(bits);head=struct.pack('<HHH',0,1,len(bits))
for n,b in bits:
    head+=struct.pack('<BBBBHHII',n%256,n%256,0,0,1,32,len(b),offset);offset+=len(b)
Path(__file__).with_name('Harbor.ico').write_bytes(head+b''.join(b for _,b in bits))
