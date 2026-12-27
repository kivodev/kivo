Shader "Kivo/Lamp" {
 Properties {
    _Color("Color", Color) = (1,1,1,1)
    _MainTex("Picture", 2D) = "white" {}
 }
 SubShader {
    Pass {
        CGPROGRAM
        #pragma vertex vert
        #pragma fragment frag
        #pragma multi_compile_instancing
        #include "UnityCG.cginc"
        struct Input { float4 vertex : POSITION; float2 uv : TEXCOORD0; UNITY_VERTEX_INPUT_INSTANCE_ID };
        struct Output { float4 pos : SV_POSITION; float2 uv : TEXCOORD0; UNITY_VERTEX_OUTPUT_STEREO };
        sampler2D _MainTex;
        float4 _MainTex_ST, _Color;
        Output vert(Input i) {
            Output o;
            UNITY_SETUP_INSTANCE_ID(i);
            UNITY_INITIALIZE_OUTPUT(Output,o);
            UNITY_INITIALIZE_VERTEX_OUTPUT_STEREO(o);
            o.pos = UnityObjectToClipPos(i.vertex);
            o.uv = TRANSFORM_TEX(i.uv,_MainTex);
            return o;
        }
        fixed4 frag(Output i) : SV_Target {
            return fixed4(tex2D(_MainTex,i.uv).rgb * _Color.rgb,1);
        }
        ENDCG
    }
 }
}
