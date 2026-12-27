Shader "Kivo/Globe" {
 SubShader {
  Pass {
   Cull Off
   CGPROGRAM
   #pragma vertex vert
   #pragma fragment frag
   #pragma multi_compile_instancing
   #include "UnityCG.cginc"
   struct Input { float4 vertex:POSITION; float4 tint:COLOR; UNITY_VERTEX_INPUT_INSTANCE_ID };
   struct Output { float4 pos:SV_POSITION; half3 tint:COLOR; UNITY_VERTEX_OUTPUT_STEREO };
   float _HouseLights;
   Output vert(Input i) {
    Output o;
    UNITY_SETUP_INSTANCE_ID(i);
    UNITY_INITIALIZE_OUTPUT(Output,o);
    UNITY_INITIALIZE_VERTEX_OUTPUT_STEREO(o);
    o.pos=UnityObjectToClipPos(i.vertex);
    o.tint=i.tint.rgb;
    return o;
   }
   half4 frag(Output i):SV_Target {
    return half4(i.tint*_HouseLights,1);
   }
   ENDCG
  }
 }
}
