#if UNITY_EDITOR
using System.IO;
using UnityEngine;
using UnityEditor;
using UnityEditor.SceneManagement;

namespace Kivo.VR
{
    public static class RoomThumbnails
    {
        // Run in the graphics-enabled editor before building a player. These are static
        // views of the actual rooms, so the headset never runs six preview cameras.
        [MenuItem("Kivo/Render room thumbnails")]
        public static void Render()
        {
            var previous=RenderTexture.active;
            var preview=EditorSceneManager.NewPreviewScene();
            var root=new GameObject("Preview");
            UnityEngine.SceneManagement.SceneManager.MoveGameObjectToScene(root,preview);
            var camera=root.AddComponent<Camera>();
            camera.scene=preview;
            camera.enabled=false;
            camera.fieldOfView=66;
            camera.nearClipPlane=.03f;
            camera.farClipPlane=180;
            camera.backgroundColor=Color.black;
            camera.clearFlags=CameraClearFlags.SolidColor;
            const int width=512,height=288;
            var target=RenderTexture.GetTemporary(width,height,24);
            var image=new Texture2D(width,height,TextureFormat.RGB24,false);
            float[] yaw={-29,0,69,36,-28,8};
            float[] pitch={0,6,1,3,3,4};
            var origin=new GameObject("Stage");
            UnityEngine.SceneManagement.SceneManager.MoveGameObjectToScene(origin,preview);
            int lights=QualitySettings.pixelLightCount;
            float brightness=Shader.GetGlobalFloat("_HouseLights");
            try
            {
                camera.targetTexture=target;
                for(int i=0;i<Rooms.Names.Length;i++)
                {
                    using var room=new Rooms(origin.transform,i);
                    room.Tick(null,1,0,.85f,false);
                    camera.transform.rotation=Quaternion.Euler(pitch[i],yaw[i],0);
                    camera.Render();
                    RenderTexture.active=target;
                    image.ReadPixels(new Rect(0,0,width,height),0,0);
                    image.Apply();
                    File.WriteAllBytes($"Assets/Kivo/Resources/Room{i}.jpg",image.EncodeToJPG(94));
                }
            }
            finally
            {
                camera.targetTexture=null;
                RenderTexture.active=previous;
                RenderTexture.ReleaseTemporary(target);
                Object.DestroyImmediate(image);
                EditorSceneManager.ClosePreviewScene(preview);
                QualitySettings.pixelLightCount=lights;
                Shader.SetGlobalFloat("_HouseLights",brightness);
            }
            AssetDatabase.Refresh();
        }
    }
}
#endif
