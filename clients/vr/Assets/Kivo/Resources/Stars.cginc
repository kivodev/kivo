// Shared by the open skies.
float3 hash3(float3 p) {
    p=frac(p*float3(.1031,.1030,.0973));
    p+=dot(p,p.yxz+33.33);
    return frac((p.xxy+p.yxx)*p.zyx);
}
float noise2(float2 q) {
    float2 p=floor(q),s=frac(q);
    s=s*s*(3-2*s);
    return lerp(lerp(hash3(float3(p,1)).x,hash3(float3(p+float2(1,0),1)).x,s.x),
                lerp(hash3(float3(p+float2(0,1),1)).x,hash3(float3(p+1,1)).x,s.x),s.y);
}
// One star per cell, never drawn smaller than a pixel so it cannot sparkle as the head moves.
float3 stars(float3 d,float cells,float share,float size,float pixel) {
    float3 id=floor(d*cells);
    float3 r=hash3(id+cells);
    if (r.x>share) return 0;
    float3 at=normalize((id+.3+.4*hash3(id+91.7))/cells);
    float reach=max(size,pixel*.85);
    float s=saturate(1-length(d-at)/reach);
    float power=(.1+pow(r.y,7)*4.5)*(size*size)/(reach*reach);
    return s*s*power*lerp(float3(1,.79,.58),float3(.68,.83,1),r.z);
}
float3 starfield(float3 d,float pixel) {
    return stars(d,23,.30,.0027,pixel)+stars(d.zxy,51,.22,.0015,pixel)*.8+stars(d.yzx,97,.26,.0010,pixel)*.8;
}
