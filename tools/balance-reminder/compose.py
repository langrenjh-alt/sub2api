"""Original score:《雾港来信 / Fog Signal》. Generate SMF + a PCM rendering using only Python's standard library."""
from pathlib import Path
import math, struct, wave, array, sys
from collections import defaultdict

BASE = Path(__file__).resolve().parent
PPQ, BPM, HZ = 480, 80, 22050
END = 16 * 4 * PPQ
# A two-note pickup (A–D), an answering falling third, and a more open B section.
# Each tuple is a hand-scored bar of (beat, duration in beats, MIDI pitch).
MELODY = [
 [(0,.65,69),(1,.82,74),(2,.4,76),(2.5,1.2,77)],
 [(.5,.6,76),(1.5,.75,72),(2.75,.8,69)],
 [(0,.7,67),(1,.68,72),(2,.4,74),(2.5,1.15,76)],
 [(.5,.58,74),(1.25,.58,72),(2,1.65,67)],
 [(0,.7,69),(1,.7,74),(2,.38,77),(2.5,1.1,81)],
 [(0,.75,79),(1.5,.65,76),(2.5,.95,72)],
 [(0,.42,74),(.75,.42,76),(1.5,.8,77),(2.75,.8,74)],
 [(0,1,72),(1.5,.55,69),(2.5,1.1,65)],
 [(0,.75,74),(1,.42,77),(1.75,.6,81),(2.75,.85,84)],
 [(.25,.65,81),(1.25,.65,79),(2.5,1.1,76)],
 [(0,.65,72),(1,.5,76),(1.75,.8,79),(3,.65,81)],
 [(0,.75,77),(1.5,.65,74),(2.5,.95,72)],
 [(0,.65,69),(1,.82,74),(2,.4,76),(2.5,1.2,77)],
 [(.5,.6,76),(1.5,.65,72),(2.5,1.1,69)],
 [(0,.7,67),(1,.7,72),(2,.55,76),(2.75,.75,74)],
 [(0,.7,72),(1,.7,69),(2,1.65,74)],
]
CHORDS=[(50,57,65),(46,53,62),(48,55,64),(45,52,60),
 (50,57,65),(53,60,69),(43,50,58),(48,55,64),
 (46,53,62),(53,60,69),(48,55,64),(43,50,58),
 (50,57,65),(46,53,62),(48,55,64),(50,57,65)]
notes=[]
def add(bar,ch,beat,length,key,vel):
    notes.append((round((bar*4+beat)*PPQ),round(length*PPQ),ch,key,vel))
for i,bar in enumerate(MELODY):
    for j,(beat,length,key) in enumerate(bar):add(i,0,beat,length,key,(78,72,66,75)[j%4]+(4 if 8<=i<12 else 0))
    bass,mid,top=CHORDS[i]
    for j,key in enumerate([bass,mid,top]):add(i,2,j/12,3.45-j/12,key,40+j)
    for beat,key in [(0.5,mid+12),(1.5,top+12),(3,mid+12)]:add(i,1,beat,.36,key,47 if beat<3 else 41)
def vlq(n):
    b=[n&127];n>>=7
    while n:b.insert(0,128|(n&127));n>>=7
    return bytes(b)
def meta(t,b):return bytes([255,t])+vlq(len(b))+b
def track(name,ev):
    b=bytearray(b'\x00'+meta(3,name.encode('ascii')));prev=0
    for tick,order,data in sorted(ev):
        b.extend(vlq(tick-prev)+data);prev=tick
    b.extend(vlq(END-prev)+b'\xff\x2f\x00')
    return b'MTrk'+struct.pack('>I',len(b))+b
tracks=[track('Fog Signal | Original for Z30',[(0,0,meta(81,(750000).to_bytes(3,'big'))),(0,1,meta(88,bytes([4,2,24,8])))])]
for ch,program,name in [(0,8,'Celesta - beacon'),(1,12,'Marimba - answer'),(2,89,'Warm pad - tide')]:
    ev=[(0,-1,bytes([192+ch,program]))]
    for tick,length,c,key,v in notes:
        if ch==c:ev.extend([(tick,1,bytes([144+ch,key,v])),(tick+length,0,bytes([128+ch,key,0]))])
    tracks.append(track(name,ev))
(BASE/'FogSignal.mid').write_bytes(b'MThd'+struct.pack('>IHHH',6,1,len(tracks),PPQ)+b''.join(tracks))
# Matching PCM for systems without a sequencer. Partial-sine synthesis with separate
# mallet/pad envelopes. No samples, OS sound or third-party recordings.
tau=math.tau;sec=.75/PPQ;frames=48*HZ
mix=array.array('f',[0.0])*frames
for tick,length,ch,key,vel in notes:
    start=round(tick*sec*HZ);held=length*sec
    tail=[.45,.22,.48][ch];freq=440*2**((key-69)/12)
    w=tau*freq/HZ
    for i in range(min(frames-start,round((held+tail)*HZ))):
        t=i/HZ;phase=w*i
        env=min(1,t/[.009,.005,.22][ch])*(max(0,1-max(0,t-held)/tail)**2)
        if ch==0:v=(math.sin(phase)+.32*math.sin(2.01*phase)*math.exp(-5*t)+.16*math.sin(3.98*phase)*math.exp(-8*t))*math.exp(-1.65*t)
        elif ch==1:v=(math.sin(phase)+.21*math.sin(4*phase))*math.exp(-4.7*t)
        else:v=.42*math.sin(phase)+.15*math.sin(phase*1.002)+.075*math.sin(phase*2)
        mix[start+i]+=v*env*vel/100
peak=max(abs(x) for x in mix);pcm=array.array('h',(round(20000*x/peak) for x in mix))
if sys.byteorder!='little':pcm.byteswap()
with wave.open(str(BASE/'FogSignal.wav'),'wb') as out:
    out.setparams((1,2,HZ,frames,'NONE','not compressed'));out.writeframes(pcm.tobytes())
print('Fog Signal: 16 bars, 4/4, 80 BPM, 48.000 seconds, %d notes, 3 instruments'%len(notes))
