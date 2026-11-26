"""Read back both deliverable formats independently; no MIDI library required."""
from pathlib import Path
import struct, wave
root=Path(__file__).resolve().parents[1]
s=(root/'FogSignal.mid').read_bytes()
assert s[:4]==b'MThd' and struct.unpack('>IHHH',s[4:14])==(6,1,4,480)
pos=14; ends=[]; programs=[]; notes=0; tempo=None
def readvar(b,i):
    v=0
    while True:
        x=b[i];i+=1;v=v*128+(x&127)
        if not x&128:return v,i
while pos<len(s):
    assert s[pos:pos+4]==b'MTrk'
    size=int.from_bytes(s[pos+4:pos+8],'big');b=s[pos+8:pos+8+size];pos+=size+8;tick=i=0;live=set()
    while i<size:
        d,i=readvar(b,i);tick+=d;event=b[i];i+=1
        if event==255:
            k=b[i];i+=1;n,i=readvar(b,i)
            if k==81:tempo=int.from_bytes(b[i:i+n],'big')
            if k==47:assert not live and i==size;ends.append(tick)
            i+=n
        elif event>>4==12:programs.append(b[i]);i+=1
        else:
            assert event>>4 in (8,9)
            pitch=b[i];i+=2;key=(event&15,pitch)
            if event>>4==9:assert key not in live;live.add(key);notes+=1
            else:live.remove(key)
assert ends==[30720]*4 and tempo==750000 and programs==[8,12,89] and notes==152
with wave.open(str(root/'FogSignal.wav'),'rb') as w:
    assert w.getnframes()/w.getframerate()==48 and w.getsampwidth()==2
print('SCORE_OK MIDI=48.000s PCM=48.000s BPM=80 bars=16 notes=152 programs=8,12,89 hanging_notes=0')
