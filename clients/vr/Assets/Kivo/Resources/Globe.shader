Shader "Kivo/Globe" {
 Properties { _MainTex("Blue Marble",2D)="white" {} _Earth("Earth",Float)=0 }
 SubShader {
  Pass {
   Cull Off
   CGPROGRAM
   #pragma vertex vert
   #pragma fragment frag
   #pragma multi_compile_instancing
   #include "UnityCG.cginc"
   struct Input { float4 vertex:POSITION; float4 tint:COLOR; float2 uv:TEXCOORD0; UNITY_VERTEX_INPUT_INSTANCE_ID };
   struct Output { float4 pos:SV_POSITION; float2 uv:TEXCOORD0; half3 tint:COLOR; UNITY_VERTEX_OUTPUT_STEREO };
   float _Earth,_HouseLights;
   sampler2D _MainTex;
   Output vert(Input i) {
    Output o;
    UNITY_SETUP_INSTANCE_ID(i);
    UNITY_INITIALIZE_OUTPUT(Output,o);
    UNITY_INITIALIZE_VERTEX_OUTPUT_STEREO(o);
    o.pos=UnityObjectToClipPos(i.vertex);
    o.tint=i.tint.rgb;
    o.uv=i.uv;
    return o;
   }
   half4 frag(Output i):SV_Target {
    if (_Earth<.5) return half4(i.tint*_HouseLights,1);
    // The source contains two orthographic hemispheres. Use the eastern disc.
    float2 p=(i.uv-.5)*2.08;
    float r=length(p);
    clip(1.024-r);
    half3 globe=tex2D(_MainTex,float2(.75,.5)+p*float2(.217,.434)).rgb;
    half day=smoothstep(-.26,.22,-p.x+.34*p.y+.34*sqrt(saturate(1-r*r)));
    half3 sky=half3(.08,.42,1)*exp2(-95*abs(1-r));
    return half4((globe*step(r,1)*(.024+day)+sky*(.18+day))*(_HouseLights+.08),1);
   }
   ENDCG
  }
 }
}
