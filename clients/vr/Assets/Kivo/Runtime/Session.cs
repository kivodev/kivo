using System;
using UnityEngine;

namespace Kivo.VR
{
    public sealed partial class Cinema
    {
        bool temporaryLogin;

        void StartSession()
        {
#if UNITY_ANDROID && !UNITY_EDITOR
            if (PlayerPrefs.HasKey("client") && PlayerPrefs.HasKey("server"))
            {
                try
                {
                    using var vault=new AndroidJavaClass("watch.kivo.vr.KivoSession");
                    using var activity=Activity();
                    using var restored=new KivoApi(server);
                    string token=vault.CallStatic<string>("load",activity,Identity(restored.Server));
                    if (!string.IsNullOrEmpty(token))
                    {
                        api=new KivoApi(restored.Server,token);
                        Debug.Log("KivoSession restored");
                        Home();
                        return;
                    }
                }
                catch (Exception e) { Debug.LogWarning("KivoSession restore failed "+e.GetType().Name); }
            }
#endif
            Login();
        }

#if UNITY_ANDROID && !UNITY_EDITOR
        static AndroidJavaObject Activity()
        {
            using var unity=new AndroidJavaClass("com.unity3d.player.UnityPlayer");
            return unity.GetStatic<AndroidJavaObject>("currentActivity");
        }
        static string Identity(string origin) => origin+"\n"+PlayerPrefs.GetString("client");
#endif

        void RememberSession()
        {
#if UNITY_ANDROID && !UNITY_EDITOR
            temporaryLogin=true;
            try
            {
                using var vault=new AndroidJavaClass("watch.kivo.vr.KivoSession");
                using var activity=Activity();
                temporaryLogin=!vault.CallStatic<bool>("save",activity,Identity(api.Server),api.Token);
                if (!temporaryLogin) Debug.Log("KivoSession verified encrypted storage");
            }
            catch (Exception e) { Debug.LogWarning("KivoSession save failed "+e.GetType().Name); }
#endif
        }

        void ForgetSession()
        {
#if UNITY_ANDROID && !UNITY_EDITOR
            try
            {
                using var vault=new AndroidJavaClass("watch.kivo.vr.KivoSession");
                using var activity=Activity();
                vault.CallStatic("clear",activity);
            }
            catch (Exception e) { Debug.LogWarning("KivoSession removal failed "+e.GetType().Name); }
#endif
            temporaryLogin=false;
            api?.Dispose();
            api=null;
            username=query="";
            Login();
        }
    }
}
