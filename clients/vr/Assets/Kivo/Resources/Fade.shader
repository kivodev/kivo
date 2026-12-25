Shader "Kivo/Fade" {
 Properties { _Opacity ("Opacity",Range(0,1))=0 }
 SubShader {
    Tags { "Queue"="Overlay+100" }
    ZTest Always ZWrite Off Cull Off Blend SrcAlpha OneMinusSrcAlpha
    Pass {
        CGPROGRAM
        #pragma vertex vert
        #pragma fragment frag
        #pragma multi_compile_instancing
        #include "UnityCG.cginc"
        struct Input { float4 vertex:POSITION; UNITY_VERTEX_INPUT_INSTANCE_ID };
        struct Output { float4 pos:SV_POSITION; UNITY_VERTEX_OUTPUT_STEREO };
        float _Opacity;
        Output vert(Input i) {
            Output o;
            UNITY_SETUP_INSTANCE_ID(i);
            UNITY_INITIALIZE_OUTPUT(Output,o);
            UNITY_INITIALIZE_VERTEX_OUTPUT_STEREO(o);
            o.pos=float4(i.vertex.xy*2,0.5,1);
            return o;
        }
        fixed4 frag(Output i):SV_Target { return fixed4(0,0,0,_Opacity); }
        ENDCG
    }
 }
}
