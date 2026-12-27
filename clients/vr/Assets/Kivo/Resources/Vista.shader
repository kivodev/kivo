Shader "Kivo/Vista" {
 Properties { _Kind("Winter, lake, dusk, space",Float)=0 _Water("Water level",Float)=-1.6 _Aurora("Strength of the lights",Float)=1 }
 SubShader {
    Tags { "Queue"="Geometry+400" }
    Cull Front ZWrite Off
    Pass {
        CGPROGRAM
        #pragma vertex vert
        #pragma fragment frag
        #pragma target 3.0
        #pragma multi_compile_instancing
        #include "UnityCG.cginc"
        #include "Stars.cginc"
        struct Input { float4 vertex:POSITION; UNITY_VERTEX_INPUT_INSTANCE_ID };
        struct Output { float4 pos:SV_POSITION; float3 p:TEXCOORD0; float3 eye:TEXCOORD1; UNITY_VERTEX_OUTPUT_STEREO };
        float _HouseLights;
        Output vert(Input i) {
            Output o;
            UNITY_SETUP_INSTANCE_ID(i);
            UNITY_INITIALIZE_OUTPUT(Output,o);
            UNITY_INITIALIZE_VERTEX_OUTPUT_STEREO(o);
            o.pos=UnityObjectToClipPos(i.vertex);
            o.p=i.vertex.xyz;
            o.eye=mul(unity_WorldToObject,float4(_WorldSpaceCameraPos,1)).xyz;
            return o;
        }
        float _Kind,_Water,_Aurora;
        // Quiet around the picture; colour gathers to the sides, overhead and behind.
        float away(float3 d) { return smoothstep(.10,.95,1-d.z); }

        // A small warm light on the far shore or hillside, with a soft halo.
        float3 lamp(float3 d,float a,float e,float size,float pixel) {
            float l=length(d-normalize(float3(sin(a),e,cos(a))));
            float reach=max(size,pixel*1.3);
            return float3(1,.52,.17)*(smoothstep(reach,reach*.35,l)*.85*(size*size)/(reach*reach)+.040*exp2(-l/(size*3.5)));
        }

        // Height along the horizon, without a seam behind the viewer.
        float around(float2 h,float f,float seed) {
            return noise2(h*f+seed)*.56+noise2(h*f*2.3+seed*1.7)*.27+noise2(h*f*5.7+seed)*.12+noise2(h*f*14+seed)*.05;
        }

        // Fewer stars around the picture than behind the seat.
        float3 sparse(float3 d,float pixel) { return starfield(d,pixel)*lerp(.22,.60,smoothstep(.05,.75,1-d.z)); }

        // A snowed-in forest at blue hour. Each row of trees stands deeper in the falling snow.
        float3 winter(float3 d,float pixel) {
            float2 h=normalize(d.xz);
            // The sun has just gone down behind the woods on the left.
            float glow=pow(saturate(dot(h,normalize(float2(-.94,.10)))*.5+.5),5);
            float3 fog=lerp(float3(.074,.112,.200),float3(.235,.140,.185),glow);
            float up=d.y/max(length(d.xz),.05),a=atan2(d.x,d.z)*.15915494+.5;
            float3 c=lerp(fog*float3(1.12,1.0,1.0),float3(.026,.040,.105),smoothstep(0,1.0,up));
            c+=float3(.260,.095,.040)*glow*exp2(-pow((up-.19)/.13,2));
            float hill=.15+.16*around(h,1.9,3);
            c=lerp(c,lerp(fog,lerp(float3(.046,.072,.138),float3(.120,.082,.140),glow),smoothstep(0,.2,up)),smoothstep(hill+pixel*2,hill-pixel*2,up));
            [unroll] for (int k=0;k<5;k++) {
                float t=k/4.,near=t*t;
                float count=floor(lerp(460,92,sqrt(t)));
                float base=lerp(.040,-.115,near)+.030*(1-t*.3)*(noise2(h*(2.4+k)+k*9)-.5);
                float tall=lerp(.060,.33,near);
                float soft=pixel*(1+t);
                float3 snow=lerp(fog*.98,lerp(float3(.105,.150,.250),float3(.205,.160,.235),glow),t*.8);
                c=lerp(c,snow,smoothstep(base+soft,base-soft,up));
                float cover=0,row=0;
                float x=a*count,cell=floor(x);
                [unroll] for (int j=-1;j<=1;j++) {
                    float id=fmod(cell+j+count,count);
                    float3 r=hash3(float3(id,k*17+3,5));
                    if (r.x<.20+.35*step(.62,noise2(float2(id*.11,k)))) continue;
                    float high=tall*(.38+.85*r.y*r.y+.12*r.x);
                    float e=(up-base+.004)/high;
                    if (e<0 || e>1) continue;
                    float middle=cell+j+.5+(r.z-.5)*.7;
                    // Boughs: wide at each skirt, drawn in toward the next.
                    float side=x>middle?.37:0;
                    float tier=frac(pow(e,.85)*(9+5*r.z)+r.x+side);
                    float wide=(1-e)*(.40+.20*(1-tier)+.16*noise2(float2(e*31+id,side*9+k)))*(.42+.30*r.y)+.010;
                    float edge=max(pixel*count*.159,.02);
                    float here=smoothstep(wide+edge,wide-edge,abs(x-middle));
                    if (here>cover) { cover=here; row=e+.25*tier; }
                }
                float3 tree=lerp(fog*.86,float3(.020,.029,.041),pow(t,.8));
                tree+=float3(.030,.038,.050)*smoothstep(.55,1.2,row)*t;
                tree=lerp(tree,fog,exp2(-row*4.5)*lerp(.85,.52,t));
                c=lerp(c,tree,cover);
                // Cabins between the trees.
                if (k==2) c+=lamp(d,-.93,.050,.0074,pixel)+lamp(d,-.955,.047,.0058,pixel)+lamp(d,-1.40,.062,.0074,pixel)+lamp(d,-1.86,.054,.0060,pixel)+lamp(d,-1.885,.058,.0074,pixel)+lamp(d,-2.16,.064,.0068,pixel);
            }
            return c;
        }

        // Curtains of light, strongest behind the viewer and gone before they reach the picture.
        float3 aurora(float3 d) {
            float a=atan2(d.x,-d.z),t=_Time.y;
            float gate=smoothstep(-.85,.45,-d.z/max(length(d.xz),.05));
            if (gate<=0) return 0;
            float3 sum=0;
            [unroll] for (int k=0;k<2;k++) {
                float base=.20+.17*k+.07*sin(a*1.5+k*2.1+t*.03)+.09*(noise2(float2(a*2.1+k*7,t*.028))-.5);
                float e=(d.y-base)/(.36+.1*k);
                if (e<=0) continue;
                float rays=.55+.6*noise2(float2(a*21+4*noise2(float2(a*5,t*.05))+k*11,t*.06));
                float body=smoothstep(0,.16,e)*exp2(-e*3.1)*smoothstep(.2,.75,noise2(float2(a*1.2+k*5.3,t*.02+k)));
                sum+=lerp(lerp(float3(.08,.62,.36),float3(.10,.36,.62),smoothstep(.05,.45,e)),float3(.52,.16,.56),smoothstep(.35,1.0,e))*body*lerp(rays,.8,saturate(e*.6));
            }
            return sum*gate*.42;
        }
        float3 lakeside(float3 d,float pixel) {
            float2 h=normalize(d.xz);
            float3 low=lerp(float3(.016,.038,.060),float3(.026,.060,.078),smoothstep(.2,1.4,1-h.y));
            float3 c=lerp(low,float3(.0050,.0070,.0240),smoothstep(0,.6,d.y));
            if (_Aurora>0) c+=aurora(d)*_Aurora;
            c+=sparse(d,pixel)*.75*smoothstep(.12,.45,d.y);
            // The valley opens ahead, so the ground beside the picture stays low and even.
            float open=lerp(1,.30,smoothstep(.45,.98,h.y));
            float4 size=float4(.27,.20,.125,.040),fine=float4(1.6,2.5,3.9,8);
            [unroll] for (int k=0;k<4;k++) {
                float top=size[k]*open*(.35+1.05*around(h,fine[k],k*7+4));
                if (k==3) top+=.010*noise2(h*95)+.006*noise2(h*210);
                float3 tone=k==0?float3(.0150,.0225,.0430):k==1?float3(.0085,.0155,.0300):k==2?float3(.0042,.0092,.0170):float3(.0016,.0028,.0046);
                // Mist pools at the foot of every ridge.
                tone=lerp(tone,low*1.05,(k==3?.25:.80)*exp2(-d.y/(.020+.012*(3-k))));
                c=lerp(c,tone,smoothstep(top+pixel*1.2,top-pixel*1.2,d.y));
            }
            // A village across the water, off to the left.
            [unroll] for (int j=0;j<9;j++) {
                float3 r=hash3(float3(j,3,8));
                c+=lamp(d,-1.16-.030*j-.075*r.x-(j>5?.13:0),.003+.020*r.y*r.y,.0014+.0022*r.z*r.z,pixel);
            }
            return c;
        }

        // Last light over open sand.
        float3 dusk(float3 d,float pixel) {
            float2 h=normalize(d.xz);
            float west=saturate(dot(h,normalize(float2(.96,.28)))*.5+.5);
            float3 low=lerp(float3(.017,.017,.030),float3(.560,.205,.070),west*west*west*west*west);
            float3 mid=lerp(float3(.010,.012,.026),float3(.150,.056,.105),west*west*west);
            float e=max(0,d.y);
            float3 c=lerp(low,mid,smoothstep(0,.20,e));
            c=lerp(c,lerp(float3(.0050,.0085,.0260),float3(.012,.020,.058),west),smoothstep(.10,.62,e));
            float band=dot(d,normalize(float3(.80,.10,.52)));
            c+=float3(.0060,.0062,.0088)*exp2(-band*band*22)*(.35+noise2(d.xz*5+d.y*3))*smoothstep(.2,.6,e);
            c+=sparse(d,pixel)*.85*smoothstep(.16,.55,e);
            return c;
        }
        float3 space(float3 d,float pixel) {
            float band=dot(d,normalize(float3(.42,.86,.18)));
            float2 q=float2(d.x+d.y*.6,d.z-d.y*.5);
            float2 bend=float2(noise2(q*2.1+3),noise2(q*2.1+17))-.5;
            // Three planes averaged, so clouds never stretch into streaks.
            float3 s=d+float3(bend,bend.x-bend.y)*.22;
            float cloud=(noise2(s.xy*3.1+5)+noise2(s.yz*3.1+15)+noise2(s.zx*3.1+25))*.21
                       +(noise2(s.xy*8.3+7)+noise2(s.yz*8.3+17)+noise2(s.zx*8.3+27))*.123;
            float veil=exp2(-band*band*5)*smoothstep(.36,.70,cloud);
            // Teal through violet to rose, with dark lanes of dust.
            float hue=noise2(q*1.3+bend+21);
            float3 tint=lerp(lerp(float3(.020,.110,.150),float3(.080,.050,.190),smoothstep(.25,.52,hue)),float3(.210,.060,.105),smoothstep(.50,.78,hue));
            float dust=smoothstep(.62,.30,noise2(q*4.3+bend*2+40));
            float3 c=float3(.0011,.0015,.0034)+tint*veil*lerp(.35,1,dust)*lerp(.10,.85,away(d));
            return c+sparse(d,pixel);
        }
        float4 frag(Output i):SV_Target {
            float3 d=normalize(i.p);
            float pixel=length(fwidth(d))+1e-5;
            float3 c;
            if (_Kind<.5) c=winter(d,pixel);
            else if (_Kind<1.5) {
                float glass=1;
                if (d.y<0) {
                    float2 q=d.xz*(-_Water/max(-d.y,.004));
                    float2 r=float2(noise2(q*float2(.7,1.9)+_Time.y*.07),noise2(q*float2(.9,2.3)+7-_Time.y*.06))-.5;
                    glass=lerp(.16,.80,pow(1+d.y,3));
                    float calm=saturate(1.1-length(q)*.02);
                    d=normalize(float3(d.x+r.x*.022*calm,max(.0008,-d.y+r.y*.030*calm),d.z));
                    pixel*=2;
                }
                c=lakeside(d,pixel)*glass;
            }
            else if (_Kind<2.5) c=dusk(d,pixel);
            else c=space(d,pixel);
            c*=.22+.78*_HouseLights;
            float speck=frac(sin(dot(i.pos.xy,float2(12.9898,78.233)))*43758.5453);
            c+=(speck-.5)*(.0010+.010*sqrt(saturate(c.g)));
            return float4(max(0,c),1);
        }
        ENDCG
    }
 }
}
