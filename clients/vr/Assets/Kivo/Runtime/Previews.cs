using System;
using System.Collections.Generic;
using System.Threading;
using System.Threading.Tasks;
using Newtonsoft.Json.Linq;
using UnityEngine;
using WebP;

namespace Kivo.VR
{
    // Small pictures along the timeline. The server makes them ahead of time as
    // sheets of frames. A sheet stays in memory so moving along it costs only a copy.
    internal sealed class Previews : IDisposable
    {
        const int Kept=3;
        readonly KivoApi api;
        readonly CancellationTokenSource open=new();
        readonly LinkedList<(int index,byte[] pixels,int width,int height)> sheets=new();
        string folder;
        string[] names;
        int interval, width, height, columns, rows, shown=-1, wanted=-1;
        bool loading;
        byte[] frame;

        public Texture2D Picture { get; private set; }

        public Previews(KivoApi api,JToken delivery)
        {
            this.api=api;
            var url=(string)delivery?["url"];
            if ((bool?)delivery?["ready"]==true && !string.IsNullOrEmpty(url)) _=Read(url);
        }

        async Task Read(string url)
        {
            try
            {
                var about=await api.Send("GET",url,null,open.Token);
                interval=(int)about["intervalMs"];
                width=(int)about["width"];
                height=(int)about["height"];
                columns=(int)about["columns"];
                rows=(int)about["rows"];
                if (interval<1 || width<1 || height<1 || columns<1 || rows<1 || width>1920 || height>1920) return;
                folder=url.Substring(0,url.LastIndexOf('/')+1);
                names=about["sheets"].ToObject<string[]>();
                if (wanted>=0) _=Fetch();
            }
            catch (Exception e) { if (!open.IsCancellationRequested) Debug.LogWarning("Kivo previews unavailable: "+e.GetType().Name); }
        }

        // Puts the frame for this moment in Picture. False while its sheet is still on the way.
        public bool Show(long ms)
        {
            if (names==null) { wanted=0; return false; }
            int index=(int)(ms/interval),each=columns*rows,sheet=index/each;
            if (sheet<0 || sheet>=names.Length) return false;
            var node=Find(sheet);
            if (node==null)
            {
                wanted=sheet;
                if (!loading) _=Fetch();
                return false;
            }
            if (index==shown) return true;
            sheets.Remove(node);
            sheets.AddFirst(node);
            var (_,pixels,w,h)=node.Value;
            int column=index%each%columns,row=index%each/columns;
            // Rows run from the bottom of the sheet up.
            int left=column*width,bottom=h-(row+1)*height;
            if (left+width>w || bottom<0) return false;
            frame??=new byte[width*height*4];
            for (int y=0;y<height;y++) Buffer.BlockCopy(pixels,((bottom+y)*w+left)*4,frame,y*width*4,width*4);
            if (!Picture) Picture=new Texture2D(width,height,TextureFormat.RGBA32,false) { wrapMode=TextureWrapMode.Clamp };
            Picture.LoadRawTextureData(frame);
            Picture.Apply(false);
            shown=index;
            return true;
        }

        LinkedListNode<(int index,byte[] pixels,int width,int height)> Find(int sheet)
        {
            var node=sheets.First;
            while (node!=null && node.Value.index!=sheet) node=node.Next;
            return node;
        }

        // One at a time, always the newest asked for: a fast drag skips the sheets it passed.
        async Task Fetch()
        {
            if (names==null || loading) return;
            loading=true;
            try
            {
                while (wanted>=0)
                {
                    int index=wanted;
                    wanted=-1;
                    if (Find(index)!=null) continue; // Asked for again while it was on the way.
                    var bytes=await api.Bytes(folder+names[index],open.Token);
                    int w=0,h=0;
                    var pixels=await Task.Run(()=>
                    {
                        Texture2DExt.GetWebPDimensions(bytes,out w,out h);
                        if (w<1 || h<1 || (long)w*h>40000000) throw new FormatException();
                        return Texture2DExt.LoadRGBAFromWebP(bytes,ref w,ref h,false,out _);
                    },open.Token);
                    if (open.IsCancellationRequested) return;
                    sheets.AddFirst((index,pixels,w,h));
                    if (sheets.Count>Kept) sheets.RemoveLast();
                }
            }
            catch (Exception e)
            {
                names=null; // Times alone from here on, rather than asking again every frame.
                if (!open.IsCancellationRequested) Debug.LogWarning("Kivo preview failed: "+e.GetType().Name);
            }
            finally { loading=false; }
        }

        public void Dispose()
        {
            open.Cancel();
            sheets.Clear();
            if (Picture) UnityEngine.Object.Destroy(Picture);
        }
    }
}
