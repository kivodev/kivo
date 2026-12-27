using System;
using System.IO;
using System.Linq;
using UnityEditor;
using UnityEditor.Build;
using Valve.OpenXR.Utils;
using UnityEditor.Build.Reporting;
using UnityEditor.SceneManagement;
using UnityEditor.XR.Management;
using UnityEditor.XR.Management.Metadata;
using UnityEditor.XR.OpenXR.Features;
using UnityEngine;
using UnityEngine.Rendering;
using UnityEngine.XR.Management;
using UnityEngine.XR.OpenXR;
using UnityEngine.XR.OpenXR.Features.Interactions;

namespace Kivo.VR.Editor
{
    public static class CinemaBuild
    {
        const string Scene = "Assets/Cinema.unity";

        const BuildTarget Target = BuildTarget.StandaloneWindows64;

        [MenuItem("Kivo/Configure PC VR")]
        public static void Configure() => ConfigureTarget(BuildTargetGroup.Standalone);

        static void ConfigureTarget(BuildTargetGroup Group)
        {
            if (!EditorBuildSettings.TryGetConfigObject<XRGeneralSettingsPerBuildTarget>(
                XRGeneralSettings.k_SettingsKey,out var settings))
            {
                settings = ScriptableObject.CreateInstance<XRGeneralSettingsPerBuildTarget>();
                AssetDatabase.CreateAsset(settings,"Assets/CinemaXR.asset");
                EditorBuildSettings.AddConfigObject(XRGeneralSettings.k_SettingsKey,settings,true);
            }
            if (!settings.HasManagerSettingsForBuildTarget(Group))
                settings.CreateDefaultManagerSettingsForBuildTarget(Group);
            var general = settings.SettingsForBuildTarget(Group);
            general.InitManagerOnStart = true;
            var manager = general.Manager;
            if (!manager.activeLoaders.OfType<OpenXRLoader>().Any() &&
                !XRPackageMetadataStore.AssignLoader(manager,typeof(OpenXRLoader).FullName,Group))
                throw new InvalidOperationException("OpenXR loader registration failed.");
            EditorUtility.SetDirty(general);
            EditorUtility.SetDirty(settings);
            FeatureHelpers.RefreshFeatures(Group);
            var openXR = OpenXRSettings.GetSettingsForBuildTargetGroup(Group);
            foreach (var feature in openXR.GetFeatures())
            {
                if (feature is SteamFrameControllerProfile or OculusTouchControllerProfile or ValveIndexControllerProfile
                    or HTCViveControllerProfile or MicrosoftMotionControllerProfile)
                {
                    feature.enabled = true;
                    EditorUtility.SetDirty(feature);
                }
            }
            if (openXR.GetFeature<OculusTouchControllerProfile>()?.enabled != true)
                throw new InvalidOperationException("OpenXR controller profiles missing.");
            EditorUtility.SetDirty(openXR);
            if (openXR.GetFeature<SteamFrameControllerProfile>()?.enabled != true)
                throw new InvalidOperationException("Steam Frame profile missing.");
            if (Group == BuildTargetGroup.Android)
            {
                PlayerSettings.SetUseDefaultGraphicsAPIs(BuildTarget.Android,false);
                PlayerSettings.SetGraphicsAPIs(BuildTarget.Android,new[] { GraphicsDeviceType.Vulkan });
                PlayerSettings.SetScriptingBackend(NamedBuildTarget.Android,ScriptingImplementation.IL2CPP);
                PlayerSettings.SetApplicationIdentifier(NamedBuildTarget.Android,"watch.kivo.vr");
                PlayerSettings.Android.targetArchitectures=AndroidArchitecture.ARM64;
                PlayerSettings.Android.minSdkVersion=AndroidSdkVersions.AndroidApiLevel29;
                PlayerSettings.Android.targetSdkVersion=AndroidSdkVersions.AndroidApiLevelAuto;
                PlayerSettings.Android.forceInternetPermission=true;
            }
            else
            {
                PlayerSettings.SetUseDefaultGraphicsAPIs(Target,false);
                PlayerSettings.SetGraphicsAPIs(Target,new[] { GraphicsDeviceType.Direct3D11 });
            }
            PlayerSettings.colorSpace=ColorSpace.Linear;
            if (!File.Exists(Scene))
            {
                if (!Application.isBatchMode && !EditorSceneManager.SaveCurrentModifiedScenesIfUserWantsTo())
                    throw new OperationCanceledException();
                var scene=EditorSceneManager.NewScene(NewSceneSetup.EmptyScene,NewSceneMode.Single);
                new GameObject("Kivo VR",typeof(Cinema));

                if (!EditorSceneManager.SaveScene(scene,Scene)) throw new IOException("Cannot save the cinema.");

            }
            EditorBuildSettings.scenes=new[] { new EditorBuildSettingsScene(Scene,true) };
            AssetDatabase.SaveAssets();
        }

        [MenuItem("Kivo/Build Steam Frame APK")]
        public static void Frame()
        {
            ConfigureTarget(BuildTargetGroup.Android);
            EditorUserBuildSettings.buildAppBundle=false;
            var report=BuildPipeline.BuildPlayer(new[] { Scene },"Builds/Frame/KivoVR.apk",BuildTarget.Android,BuildOptions.None);
            if (report.summary.result != BuildResult.Succeeded) throw new Exception("Steam Frame build failed.");
        }

        [MenuItem("Kivo/Build Windows")]
        public static void Windows()
        {
            Configure();
            var report=BuildPipeline.BuildPlayer(new[] { Scene },"Builds/Windows/KivoVR.exe",Target,BuildOptions.None);
            if (report.summary.result != BuildResult.Succeeded) throw new Exception("Windows build failed.");
        }
    }
}
