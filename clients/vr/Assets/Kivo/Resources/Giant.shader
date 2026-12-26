Shader "Kivo/Giant" {
 SubShader {
  Pass {
   CGPROGRAM
   #pragma vertex vert
   #pragma fragment frag
   #pragma multi_compile_instancing
   #include "UnityCG.cginc"
   struct Input { float4 vertex:POSITION; float2 uv:TEXCOORD0; UNITY_VERTEX_INPUT_INSTANCE_ID };
   struct Output { float4 pos:SV_POSITION; float2 uv:TEXCOORD0; UNITY_VERTEX_OUTPUT_STEREO };
   float _HouseLights;
   Output vert(Input i){
    Output o;
    UNITY_SETUP_INSTANCE_ID(i);
    UNITY_INITIALIZE_OUTPUT(Output,o);
    UNITY_INITIALIZE_VERTEX_OUTPUT_STEREO(o);
    o.pos=UnityObjectToClipPos(i.vertex);
    o.uv=i.uv;
    return o;
   }
   float hash(float2 p){
    float3 q=frac(p.xyx*.1031);
    q+=dot(q,q.yzx+33.33);
    return frac((q.x+q.y)*q.z);
   }
   float noise(float2 p){
    float2 b=floor(p), f=frac(p);
    f=f*f*(3-2*f);
    return lerp(lerp(hash(b),hash(b+float2(1,0)),f.x),lerp(hash(b+float2(0,1)),hash(b+1),f.x),f.y);
   }
   half4 frag(Output i):SV_Target{
    float2 p=(i.uv-.5)*2.06;
    float r=dot(p,p);
    clip(1.035-r);
    float3 n=float3(p,sqrt(saturate(1-r)));
    float2 q=float2(atan2(n.x,n.z),n.y);
    float v=noise(q*float2(9,26));
    q.y+=.033*v+.012*noise(q*float2(28,80))+.005*noise(q*160);
    float bands=noise(q*float2(2,17))*.57+noise(q*float2(5,49))*.31+noise(q*float2(16,182))*.12;
    float3 c=lerp(float3(.32,.091,.045),float3(.99,.82,.54),smoothstep(.16,.72,bands));
    c=lerp(c,float3(.61,.6,.61),saturate(.17+.42*sin(q.y*32+v*.4)));
    float sun=saturate(dot(n,normalize(float3(.68,.57,.05))));
    float3 rim=float3(.42,.72,1)*exp2(-105*abs(1-r));
    return half4((_HouseLights+.03)*(step(r,1)*c*(.025+1.1*sun)+rim*(.22+sun)),1);
   }
   ENDCG
  }
 }
}
