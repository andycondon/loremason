"""Draws the README's pictures into docs/images, each in a light and a dark version.

Run it from anywhere: python3 tools/pictures.py. It needs only Python. It fails,
and writes nothing, when a pair of colours listed in faint has less than 4.5 to 1
contrast: add a pair there for text in a new colour. "The pictures" in docs/development.md describes the style.
"""
import math
import sys
from pathlib import Path

IMAGES = Path(__file__).resolve().parent.parent / "docs" / "images"
FONT="font-family=\"-apple-system, BlinkMacSystemFont, 'Segoe UI', Inter, Helvetica, Arial, sans-serif\""
MONO="font-family=\"ui-monospace, SFMono-Regular, Menlo, Consolas, 'DejaVu Sans Mono', monospace\""
# HT headings, CY and AMBT second lines, AMBL small amber text, KIND and STX text on
# a stone; BG* the card, ST* a stone, SS its edge; AO and BO the lanes' opacity.
DARK=dict(AMB='#ffb454',AMBT='#ffb454',AMBL='#ffd9a0',BLUE='#4aa3ff',CY='#9fd0ff',INK='#0a1c2e',HT='#ffffff',BG0='#0b1f33',BG1='#143a5c',ST0='#2a5b87',ST1='#1c4467',SS='#5d9fd6',STX='#e6f2ff',KIND='#b9ddff',WL='#9fd0ff',WO='.055',FR='none',AO='.10',BO='.14')
LIGHT=dict(AMB='#f08c1a',AMBT='#9a4b00',AMBL='#7a4300',BLUE='#2f7fd1',CY='#28587f',INK='#0f2d49',HT='#0b1f33',BG0='#f4f9fe',BG1='#dfedf9',ST0='#d3e6f7',ST1='#b9d6ef',SS='#5b93c4',STX='#0f2d49',KIND='#28587f',WL='#28587f',WO='.07',FR='#c3d9ec',AO='.16',BO='.12')
globals().update(DARK)
def head(w,h,title,desc,extra=''):
    return f'''<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {w} {h}" width="{w}" height="{h}" {FONT} role="img" aria-labelledby="t d">
<title id="t">{title}</title>
<desc id="d">{desc}</desc>
<defs>
<linearGradient id="bg" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="{BG0}"/><stop offset="1" stop-color="{BG1}"/></linearGradient>
<linearGradient id="stone" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="{ST0}"/><stop offset="1" stop-color="{ST1}"/></linearGradient>
<linearGradient id="amber" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#ffc873"/><stop offset="1" stop-color="#ffa63d"/></linearGradient>
<pattern id="wall" width="96" height="48" patternUnits="userSpaceOnUse"><path d="M0 .5H96M0 24.5H96M24.5 0V24M72.5 24V48" stroke="{WL}" stroke-opacity="{WO}" fill="none"/></pattern>
{extra}</defs>
<rect x=".75" y=".75" width="{w-1.5}" height="{h-1.5}" rx="20" fill="url(#bg)" stroke="{FR}" stroke-width="1.5"/><rect width="{w}" height="{h}" rx="20" fill="url(#wall)"/>
'''
def text(x,y,s,size,fill,weight=400,anchor='start',more=''):
    return f'<text x="{x:g}" y="{y:g}" font-size="{size}" font-weight="{weight}" fill="{fill}" text-anchor="{anchor}" {more}>{s}</text>\n'

# ---- hero
def hero():
    w,h=1280,460
    o=head(w,h,'loremason: a project\'s decisions, requirements and tasks, linked and under version control','An arch built from stones named idea, question, finding, decision, task, plan and code. The keystone is the decision. Light comes through the arch, on a path that leads up to it.',
     f'<radialGradient id="glow" cx=".5" cy=".95" r=".95"><stop offset="0" stop-color="{AMB}" stop-opacity=".62"/><stop offset=".55" stop-color="{AMB}" stop-opacity=".2"/><stop offset="1" stop-color="{AMB}" stop-opacity="0"/></radialGradient>')
    o+=text(70,150,'loremason',84,HT,800,more='letter-spacing="-2.5"')
    o+=text(74,216,'A project\'s decisions, requirements',31,CY,500)
    o+=text(74,258,'and tasks, under version control.',31,CY,500)
    for i,(a,b) in enumerate([('Plain files','in a git repo'),('Linked','work to its reasons'),('Built by agents','accepted by a person')]):
        x=74+[0,150,350][i]
        o+=f'<rect x="{x}" y="326" width="3" height="48" rx="1.5" fill="{AMB}"/>'
        o+=text(x+14,345,a,18,HT,700)+text(x+14,369,b,16,CY)
    cx,cy,r,R=990,272,152,238
    o+=f'<path d="M{cx-r} {cy+122}V{cy}A{r} {r} 0 0 1 {cx+r} {cy}V{cy+122}Z" fill="url(#glow)"/>\n'
    for k,(half,top) in enumerate([(30,16),(44,40),(62,68),(84,98)]): # the path, wider as it comes closer
        o+=f'<path d="M{cx-half+5} {cy+top}H{cx+half-5}L{cx+half+5} {cy+top+[15,18,21,24][k]}H{cx-half-5}Z" fill="url(#stone)" stroke="{SS}" stroke-opacity=".75" stroke-width="1.5" stroke-linejoin="round"/>\n'
    names=['idea','question','finding','decision','task','plan','code']
    n=len(names);g=.018
    for i,nm in enumerate(names):
        a0=math.pi-(i)*math.pi/n-g; a1=math.pi-(i+1)*math.pi/n+g
        k=nm=='decision'; RR=R+(14 if k else 0); rr=r-(6 if k else 0)
        P=lambda q,a:(cx+q*math.cos(a),cy-q*math.sin(a))
        (x0,y0),(x1,y1),(x2,y2),(x3,y3)=P(RR,a0),P(RR,a1),P(rr,a1),P(rr,a0)
        o+=f'<path d="M{x0:.1f} {y0:.1f}A{RR} {RR} 0 0 1 {x1:.1f} {y1:.1f}L{x2:.1f} {y2:.1f}A{rr} {rr} 0 0 0 {x3:.1f} {y3:.1f}Z" fill="url(#{"amber" if k else "stone"})" stroke="{"#b86a10" if k and HT!="#ffffff" else "#ffe0ae" if k else SS}" stroke-width="1.5" stroke-linejoin="round"/>\n'
        am=(a0+a1)/2; mx,my=P((r+R)/2+(4 if k else 0),am)
        o+=text(mx,my+6,nm,17,'#3a2200' if k else STX,700 if k else 600,'middle')
    for sx in (cx-R,cx+r):
        for j in range(2):
            o+=f'<rect x="{sx}" y="{cy+6+j*58}" width="{R-r}" height="52" rx="5" fill="url(#stone)" stroke="{SS}" stroke-opacity=".75" stroke-width="1.5"/>\n'
    o+=f'<rect x="{cx-R-34}" y="{cy+122}" width="{2*R+68}" height="14" rx="7" fill="{SS}" fill-opacity=".45"/>\n'
    return o+'</svg>\n'

# ---- how
def how():
    w,h=1280,440
    o=head(w,h,'How a piece of work goes','A person describes the work. Agents write up the decisions and requirements. The person accepts them. Agents plan, build and review the code. The person merges it.',
     f'<linearGradient id="path" gradientUnits="userSpaceOnUse" x1="0" y1="140" x2="0" y2="305"><stop offset="0.1" stop-color="{AMB}"/><stop offset=".9" stop-color="{BLUE}"/></linearGradient>')
    yt,yb=150,296
    o+=f'<rect x="24" y="24" width="1232" height="190" rx="14" fill="{AMB}" fill-opacity="{AO}"/><rect x="24" y="226" width="1232" height="190" rx="14" fill="{BLUE}" fill-opacity="{BO}"/>\n'
    o+=text(848,112,'A person decides.',30,AMBT,800,'middle')
    o+=text(60,340,'Agents',30,CY,800)+text(60,376,'do the work.',30,CY,800)
    N=[(140,yt,'Describe it','in plain words',1),(370,yb,'Write it up','decisions, requirements',0),(545,yt,'Accept it','or send it back',1),(730,yb,'Plan','small, exact steps',0),(895,yb,'Build','code and tests',0),(1060,yb,'Review','by another agent',0),(1170,yt,'Merge','or ask for more',1)]
    d=f'M{N[0][0]} {N[0][1]}'
    for a,b in zip(N,N[1:]):
        m=(a[0]+b[0])/2
        d+=f'C{m} {a[1]} {m} {b[1]} {b[0]} {b[1]}' if a[1]!=b[1] else f'L{b[0]} {b[1]+.01}'
    o+=f'<path d="{d}" fill="none" stroke="url(#path)" stroke-width="6" stroke-linecap="round"/>\n'
    for i,(x,y,a,b,you) in enumerate(N):
        c=AMB if you else BLUE
        o+=f'<circle cx="{x}" cy="{y}" r="27" fill="{INK}" stroke="{c}" stroke-width="5"/>'+text(x,y+8,str(i+1),23,'#fff',800,'middle')
        s=-1 if you else 1
        o+=text(x,y-64 if you else y+58,a,21,HT,700,'middle')+text(x,y-42 if you else y+82,b,16,AMBL if you else CY,400,'middle')
    return o+'</svg>\n'

# ---- change
def change():
    w,h=1280,524
    o=head(w,h,'A requirement changes, and loremason lists the tasks built on it','The time that a reset link works changes from an hour to a day. The two tasks that implement that requirement are marked for another look. Another requirement and its task are not.',
    '''<style>@media (prefers-reduced-motion:no-preference){.p{animation:p 4s ease-in-out infinite}.p2{animation-delay:.5s}@keyframes p{0%,55%,100%{stroke-opacity:.25;stroke-width:3}25%{stroke-opacity:.9;stroke-width:9}}}</style>
<marker id="a" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="4" markerHeight="4" orient="auto"><path d="M0 0L10 5L0 10z" fill="REDX"/></marker>'''.replace("REDX",AMB))
    def brick(x,y,W,H,kind,t1,t2,hot,tag=None,cls=''):
        s=''
        if hot: s+=f'<rect class="p {cls}" x="{x}" y="{y}" width="{W}" height="{H}" rx="9" fill="none" stroke="{AMB}" stroke-width="4" stroke-opacity=".3"/>'
        s+=f'<rect x="{x}" y="{y}" width="{W}" height="{H}" rx="9" fill="url(#{"amber" if hot else "stone"})" stroke="{("#b86a10" if HT!="#ffffff" else "#ffe0ae") if hot else SS}" stroke-width="1.5" {"" if hot else "opacity=\'.8\'"}/>\n'
        c1,c2=('#6b3900','#2b1900') if hot else (KIND,STX)
        s+=text(x+20,y+30,kind,13,c1,700,more='letter-spacing="1.5"')
        s+=text(x+20,y+58,t1,20,c2,700)
        if t2: s+=text(x+20,y+82,t2,20,c2,700)
        if tag: s+=text(x+W-18,y+30,tag,14,c1,700,'end')
        return s
    o+=text(48,66,'One requirement changes.',30,HT,800)+text(48,102,'The tasks built on the old version are marked for another look.',22,CY)
    B=262
    o+=brick(330,B-108,285,100,'TASK','Refuse an expired','reset link',1,'look again','p2')
    o+=brick(623,B-108,285,100,'TASK','Say in the email how','long the link works',1,'look again','p2')
    o+=brick(330,B,578,76,'REQUIREMENT','Reset links expire after a day',None,1,'changed')
    o+=brick(952,B-108,280,100,'TASK','Check the length of','a new password',0)
    o+=brick(952,B,280,76,'REQUIREMENT','12 characters or more',None,0)
    o+=f'<rect x="310" y="{B+84}" width="942" height="12" rx="6" fill="{SS}" fill-opacity=".45"/>\n'
    o+=f'<rect x="48" y="{B-6}" width="206" height="88" rx="9" fill="url(#stone)" stroke="{AMB}" stroke-width="3"/>'+text(66,B+22,'THE CHANGE',13,KIND,700,more='letter-spacing="1.5"')+text(66,B+46,'An hour is too short.',17,STX,700)+text(66,B+68,'Make it a day.',17,STX,700)
    o+=f'<path d="M258 {B+38}H318" stroke="{AMB}" stroke-width="4" fill="none" marker-end="url(#a)"/>\n'
    y=B+122
    o+=f'<rect x="48" y="{y}" width="1184" height="116" rx="10" fill="#06121f" stroke="{SS}" stroke-opacity=".5"/>'
    m=f'{MONO} xml:space="preserve"'
    o+=text(70,y+28,'<tspan fill="#7fe0a8">$</tspan> mason stale',16,'#fff',600,more=m)
    for k,l in enumerate(['requirement  Reset links expire after a day','  implements  task  Refuse an expired reset link  (stale)','  implements  task  Say in the email how long the link works  (stale)']):
        o+=text(70,y+53+k*23,l,16,'#ffd9a0',400,more=m)
    return o+'</svg>\n'


def luminance(c):
    v=[int(c[i:i+2],16)/255 for i in (1,3,5)]
    v=[x/12.92 if x<=.03928 else ((x+.055)/1.055)**2.4 for x in v]
    return .2126*v[0]+.7152*v[1]+.0722*v[2]

def contrast(a,b):
    a,b=sorted((luminance(a),luminance(b)),reverse=True)
    return (a+.05)/(b+.05)

def over(c,back,opacity):
    return '#'+''.join('%02x'%round(int(c[i:i+2],16)*opacity+int(back[i:i+2],16)*(1-opacity)) for i in (1,3,5))

def faint(name,T):
    """The pairs of text and background in theme T that are too close."""
    pairs=[(t,T[t],T[b]) for t,bs in {'HT':('BG0','BG1'),'CY':('BG0','BG1'),'AMBT':('BG0','BG1'),'STX':('ST0','ST1'),'KIND':('ST0',)}.items() for b in bs]
    for bg in (T['BG0'],T['BG1']):
        yours,theirs=over(T['AMB'],bg,float(T['AO'])),over(T['BLUE'],bg,float(T['BO']))
        pairs+=[('AMBT on your lane',T['AMBT'],yours),('AMBL on your lane',T['AMBL'],yours),('HT on your lane',T['HT'],yours),('CY on the agents\' lane',T['CY'],theirs),('HT on the agents\' lane',T['HT'],theirs)]
    pairs+=[('labels on amber','#6b3900','#ffa63d'),('titles on amber','#2b1900','#ffa63d'),('the keystone','#3a2200','#ffa63d'),('step numbers','#ffffff',T['INK'])]
    pairs+=[('terminal text',c,'#06121f') for c in ('#ffffff','#ffd9a0','#7fe0a8')]
    return [f'{name}: {what} has a contrast of {contrast(a,b):.1f}' for what,a,b in pairs if contrast(a,b)<4.5]

THEMES={'dark':DARK,'light':LIGHT}
bad=[line for name,T in THEMES.items() for line in faint(name,T)]
if bad:
    sys.exit('\n'.join(bad))
for mode,T in THEMES.items():
    globals().update(T)
    for name,draw in {'hero':hero,'how-it-goes':how,'when-it-changes':change}.items():
        (IMAGES/f'{name}-{mode}.svg').write_text(draw(),encoding='utf-8')
