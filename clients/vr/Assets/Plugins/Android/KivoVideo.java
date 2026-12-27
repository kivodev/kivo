package watch.kivo.vr;

import android.content.Context;
import android.graphics.SurfaceTexture;
import android.media.AudioAttributes;
import android.media.AudioFormat;
import android.media.AudioTrack;
import android.opengl.*;
import android.os.Build;
import android.os.Handler;
import android.os.HandlerThread;
import android.os.SystemClock;
import android.util.Log;
import android.view.Surface;
import androidx.media3.common.*;
import androidx.media3.common.util.StuckPlayerException;
import androidx.media3.datasource.HttpDataSource;
import androidx.media3.exoplayer.DefaultLoadControl;
import androidx.media3.exoplayer.DefaultRenderersFactory;
import androidx.media3.exoplayer.ExoPlayer;
import androidx.media3.exoplayer.SeekParameters;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.FloatBuffer;
import java.util.concurrent.Executors;
import java.util.concurrent.ScheduledExecutorService;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicInteger;
import static android.opengl.EGL14.*;
import static android.opengl.GLES20.*;
import static android.opengl.GLES11Ext.GL_TEXTURE_EXTERNAL_OES;

/** Media3 owns the playback clock. Decode and transfer run off Unity's render thread. */
public final class KivoVideo implements Player.Listener {
    private final HandlerThread thread = new HandlerThread("KivoVideo");
    private final Handler worker;
    private ExoPlayer player;
    private SurfaceTexture decoder;
    private Surface surface;
    private EGLDisplay display = EGL_NO_DISPLAY;
    private EGLContext context = EGL_NO_CONTEXT;
    private EGLSurface pbuffer = EGL_NO_SURFACE;
    private final float[] transform = new float[16];
    private int matrix;
    private FloatBuffer vertices;
    private int width, height;
    // Keep in sync with MediaState in MpvDecoder.cs.
    private static final int OPENING=0, READY=1, ENDED=2, FAILED=3, AUDIO_STALLED=4, TIMED_OUT=5, OUTPUT_BLOCKED=6, LOST=7;
    private LeptonOutput output;
    private volatile int state;
    private boolean audioSelected, advancing;
    private long movedAt; // When the clock last moved. A single still check isn't buffering.
    private volatile long position;
    private volatile boolean closed;
    // The newest jump asked for, and the one the player has taken up. Until they match,
    // callers see the place they asked for and not where the player still is.
    private final AtomicInteger asked = new AtomicInteger();
    private volatile int taken;
    private volatile long target;
    private long jumpedAt;
    private boolean firstFrame;
    private ByteBuffer writable, pending, reading;
    private int frameWidth, frameHeight;
    public int outputWidth, outputHeight;

    public KivoVideo(Context app, String url, long start, boolean paused, float volume, boolean withoutAudio) {
        position = start;
        thread.start();
        worker = new Handler(thread.getLooper());
        worker.post(() -> {
            try {
                if (!withoutAudio && "Valve".equalsIgnoreCase(Build.MANUFACTURER)
                        && "Lepton".equalsIgnoreCase(Build.MODEL)) {
                    output = LeptonOutput.acquire();
                    if (output != null) {
                        // Avoid queuing yet another movie track behind a blocked output.
                        while (!closed && !output.moved()) {
                            if (output.stalled()) { blocked(); return; }
                            SystemClock.sleep(40);
                        }
                        if (closed) return;
                        Log.i("KivoVideo","Lepton output advancing");
                    }
                }
                setupSurface();
                player = new ExoPlayer.Builder(app)
                        .setRenderersFactory(new DefaultRenderersFactory(app).setEnableDecoderFallback(true))
                        // Keep what just played, so a short skip back needs no download.
                        .setLoadControl(new DefaultLoadControl.Builder().setBackBuffer(20000,true).build())
                        .setStuckPlayingDetectionTimeoutMs(4000)
                        .setLooper(worker.getLooper()).build();
                // Volume zero still uses AudioTrack as the playback clock.
                if (withoutAudio) player.setTrackSelectionParameters(player.getTrackSelectionParameters()
                        .buildUpon().setTrackTypeDisabled(C.TRACK_TYPE_AUDIO,true).build());
                player.addListener(this);
                player.setVideoSurface(surface);
                player.setVolume(volume);
                MediaItem.Builder item = new MediaItem.Builder().setUri(url);
                if (url.contains("/hls/")) item.setMimeType(MimeTypes.APPLICATION_M3U8);
                player.setMediaItem(item.build(),start);
                player.setPlayWhenReady(!paused);
                player.prepare();
                worker.post(new Runnable() {
                    public void run() {
                        if (closed || player == null || state >= ENDED) return;
                        long next = player.getCurrentPosition();
                        advancing = player.isPlaying() && next > position;
                        if (advancing) movedAt = SystemClock.elapsedRealtime();
                        position = next;
                        if (output != null && !output.moved() && output.stalled()
                                && audioSelected && player.isPlaying() && !advancing) {
                            blocked();
                            return;
                        }
                        updateState();
                        worker.postDelayed(this,100);
                    }
                });
            } catch (RuntimeException e) { fail(e.getClass().getSimpleName()); }
        });
    }

    public void onVideoSizeChanged(VideoSize size) {
        if (size.width <= 0 || size.height <= 0) return;
        float adjusted = size.width * size.pixelWidthHeightRatio;
        float scale = Math.min(1f, Math.min(1920f/adjusted,1080f/size.height));
        width = Math.max(1,Math.round(adjusted*scale));
        height = Math.max(1,Math.round(size.height*scale));
    }
    public void onTracksChanged(Tracks tracks) {
        if (!tracks.isEmpty()) audioSelected = tracks.isTypeSelected(C.TRACK_TYPE_AUDIO);
    }

    public void onPlayerError(PlaybackException e) {
        if (closed || state >= ENDED) return;
        Throwable cause = e.getCause();
        boolean stuck = cause instanceof StuckPlayerException &&
                ((StuckPlayerException)cause).stuckType == StuckPlayerException.STUCK_PLAYING_NO_PROGRESS;
        if ((stuck && audioSelected) || e.errorCode == PlaybackException.ERROR_CODE_AUDIO_TRACK_INIT_FAILED
                || e.errorCode == PlaybackException.ERROR_CODE_AUDIO_TRACK_WRITE_FAILED) {
            if (output != null && !output.moved() && output.stalled()) { blocked(); return; }
            Log.w("KivoVideo","Audio output stalled " + e.getErrorCodeName());
            state = AUDIO_STALLED;
        } else if (e.errorCode >= 2000 && e.errorCode < 3000 && !(cause instanceof HttpDataSource.InvalidResponseCodeException
                && ((HttpDataSource.InvalidResponseCodeException)cause).responseCode == 500)) {
            // The connection and not the video. A 500 is the server saying the transcode failed.
            Log.w("KivoVideo","Connection lost " + e.getErrorCodeName());
            state = LOST;
        } else if (e.errorCode == PlaybackException.ERROR_CODE_TIMEOUT) {
            Log.w("KivoVideo","Playback timeout " + e.getErrorCodeName());
            state = TIMED_OUT;
        } else fail(e.getErrorCodeName());
    }
    private void blocked() {
        Log.w("KivoVideo","Lepton mixer stopped draining PCM");
        state = OUTPUT_BLOCKED;
    }
    private void fail(String reason) {
        Log.e("KivoVideo","Playback failure " + reason);
        state = FAILED;
    }
    public void onPlaybackStateChanged(int status) {
        if (status == Player.STATE_ENDED && state < ENDED) state = ENDED;
        else updateState();
    }
    private void updateState() {
        if (closed || state >= ENDED) return;
        boolean ready = player.getPlaybackState() == Player.STATE_READY;
        state = firstFrame && ready && (!player.getPlayWhenReady() || SystemClock.elapsedRealtime() - movedAt < 500) ? READY : OPENING;
    }
    private boolean jumping() { return asked.get() != taken; }
    public int state() { return state < ENDED && jumping() ? OPENING : state; }
    public long position() { return jumping() ? target : position; }
    /** Jumps to the exact frame, or to the nearest keyframe, which shows sooner. */
    public void seek(long ms, boolean exact) {
        target = ms;
        int ticket = asked.incrementAndGet();
        worker.post(() -> {
            if (player == null || ticket != asked.get()) return;
            movedAt = 0;
            position = ms;
            jumpedAt = SystemClock.elapsedRealtime();
            player.setSeekParameters(exact ? SeekParameters.EXACT : SeekParameters.CLOSEST_SYNC);
            player.seekTo(ms);
            updateState();
            taken = ticket;
        });
    }
    public void onRenderedFirstFrame() {
        if (jumpedAt == 0) return;
        Log.i("KivoVideo","Jump showed a frame after " + (SystemClock.elapsedRealtime()-jumpedAt) + " ms");
        jumpedAt = 0;
    }
    public void pause(boolean paused) { worker.post(() -> { if (player != null) { movedAt=0; player.setPlayWhenReady(!paused); updateState(); } }); }
    public void volume(float level) { worker.post(() -> { if (player != null) player.setVolume(level); }); }

    // The current buffer belongs to Unity until it asks for the next frame.
    public synchronized ByteBuffer acquire() {
        if (pending == null) return null;
        if (writable == null) writable = reading;
        reading = pending;
        pending = null;
        outputWidth = frameWidth;
        outputHeight = frameHeight;
        return reading;
    }

    private void draw(SurfaceTexture image) {
        if (closed || state >= ENDED) return;
        try {
            image.updateTexImage();
            if (width == 0 || height == 0) return;
            image.getTransformMatrix(transform);
            glViewport(0,0,width,height);
            glUniformMatrix4fv(matrix,1,false,transform,0);
            glDrawArrays(GL_TRIANGLE_STRIP,0,4);
            ByteBuffer pixels;
            synchronized (this) {
                pixels = writable;
                writable = null;
            }
            int length = width*height*4;
            if (pixels == null || pixels.capacity() != length)
                pixels = ByteBuffer.allocateDirect(length).order(ByteOrder.nativeOrder());
            pixels.clear();
            glReadPixels(0,0,width,height,GL_RGBA,GL_UNSIGNED_BYTE,pixels);
            if (glGetError() != GL_NO_ERROR) { fail("frame readback"); return; }
            synchronized (this) {
                if (pending != null) writable = pending;
                pending = pixels;
                frameWidth = width;
                frameHeight = height;
            }
            if (!firstFrame) {
                firstFrame = true;
                updateState();
                Log.i("KivoVideo","Decoded first frame " + width + "x" + height);
            }
        } catch (RuntimeException e) { fail(e.getClass().getSimpleName()); }
    }

    private static int shader(int type,String source) {
        int id = glCreateShader(type);
        glShaderSource(id,source);
        glCompileShader(id);
        int[] ok = new int[1];
        glGetShaderiv(id,GL_COMPILE_STATUS,ok,0);
        if (ok[0] == 0) throw new IllegalStateException("Video shader");
        return id;
    }

    private void setupSurface() {
        display = eglGetDisplay(EGL_DEFAULT_DISPLAY);
        int[] count = new int[1];
        EGLConfig[] config = new EGLConfig[1];
        int[] spec = { EGL_SURFACE_TYPE,EGL_PBUFFER_BIT,EGL_RENDERABLE_TYPE,EGL_OPENGL_ES2_BIT,
            EGL_RED_SIZE,8,EGL_GREEN_SIZE,8,EGL_BLUE_SIZE,8,EGL_ALPHA_SIZE,8,EGL_NONE };
        if (!eglInitialize(display,null,0,null,0) ||
            !eglChooseConfig(display,spec,0,config,0,1,count,0) || count[0] == 0)
            throw new IllegalStateException("EGL config");
        context = eglCreateContext(display,config[0],EGL_NO_CONTEXT,new int[]{EGL_CONTEXT_CLIENT_VERSION,2,EGL_NONE},0);
        pbuffer = eglCreatePbufferSurface(display,config[0],new int[]{EGL_WIDTH,1920,EGL_HEIGHT,1080,EGL_NONE},0);
        if (!eglMakeCurrent(display,pbuffer,pbuffer,context)) throw new IllegalStateException("EGL context");
        int program = glCreateProgram();
        glAttachShader(program,shader(GL_VERTEX_SHADER,
            "attribute vec2 p; varying vec2 uv; uniform mat4 m; void main(){gl_Position=vec4(p,0.,1.); uv=(m*vec4(p*.5+.5,0.,1.)).xy;}"));
        glAttachShader(program,shader(GL_FRAGMENT_SHADER,
            "#extension GL_OES_EGL_image_external : require\nprecision highp float; varying vec2 uv; uniform samplerExternalOES video; void main(){gl_FragColor=texture2D(video,uv);}"));
        glLinkProgram(program);
        glGetProgramiv(program,GL_LINK_STATUS,count,0);
        if (count[0] == 0) throw new IllegalStateException("Video program");
        glUseProgram(program);
        matrix = glGetUniformLocation(program,"m");
        int location = glGetAttribLocation(program,"p");
        vertices = ByteBuffer.allocateDirect(32).order(ByteOrder.nativeOrder()).asFloatBuffer();
        vertices.put(new float[]{-1,-1,1,-1,-1,1,1,1}).rewind();
        glEnableVertexAttribArray(location);
        glVertexAttribPointer(location,2,GL_FLOAT,false,0,vertices);
        glGenTextures(1,count,0);
        int tex = count[0];
        glBindTexture(GL_TEXTURE_EXTERNAL_OES,tex);
        glTexParameteri(GL_TEXTURE_EXTERNAL_OES,GL_TEXTURE_MIN_FILTER,GL_LINEAR);
        glTexParameteri(GL_TEXTURE_EXTERNAL_OES,GL_TEXTURE_MAG_FILTER,GL_LINEAR);
        glTexParameteri(GL_TEXTURE_EXTERNAL_OES,GL_TEXTURE_WRAP_S,GL_CLAMP_TO_EDGE);
        glTexParameteri(GL_TEXTURE_EXTERNAL_OES,GL_TEXTURE_WRAP_T,GL_CLAMP_TO_EDGE);
        decoder = new SurfaceTexture(tex);
        decoder.setOnFrameAvailableListener(this::draw,worker);
        surface = new Surface(decoder);
    }

    public void close() {
        closed = true;
        worker.post(() -> {
            if (output != null) { output.release(); output = null; }
            if (decoder != null) decoder.setOnFrameAvailableListener(null);
            if (player != null) { player.removeListener(this); player.release(); player = null; }
            if (surface != null) surface.release();
            if (decoder != null) decoder.release();
            if (display != EGL_NO_DISPLAY) {
                eglMakeCurrent(display,EGL_NO_SURFACE,EGL_NO_SURFACE,EGL_NO_CONTEXT);
                if (pbuffer != EGL_NO_SURFACE) eglDestroySurface(display,pbuffer);
                if (context != EGL_NO_CONTEXT) eglDestroyContext(display,context);
                eglReleaseThread();
                eglTerminate(display);
            }
            thread.quitSafely();
        });
    }

    // Lepton can stop consuming PCM when the mixer wakes from standby. Keep a single
    // silent, hardware-paced loop across pauses, seeks and short gaps between players.
    // Its playback head also gives us an independent clock, even before Media3 starts.
    private static final class LeptonOutput {
        private static final ScheduledExecutorService cleanup = Executors.newSingleThreadScheduledExecutor();
        private static AudioTrack track;
        private static int users, generation;
        private int head;
        private long lastMovement;

        static synchronized LeptonOutput acquire() {
            if (track == null) {
                final int frames = 12000;
                byte[] silence = new byte[frames * 4];
                try {
                    track = new AudioTrack.Builder()
                            .setAudioAttributes(new AudioAttributes.Builder()
                                    .setUsage(AudioAttributes.USAGE_MEDIA)
                                    .setContentType(AudioAttributes.CONTENT_TYPE_MOVIE).build())
                            .setAudioFormat(new AudioFormat.Builder()
                                    .setEncoding(AudioFormat.ENCODING_PCM_16BIT)
                                    .setChannelMask(AudioFormat.CHANNEL_OUT_STEREO)
                                    .setSampleRate(48000).build())
                            .setTransferMode(AudioTrack.MODE_STATIC)
                            .setBufferSizeInBytes(silence.length).build();
                    if (track.write(silence,0,silence.length) != silence.length
                            || track.setLoopPoints(0,frames,-1) != AudioTrack.SUCCESS)
                        throw new IllegalStateException("Cannot loop PCM");
                    track.play();
                } catch (RuntimeException e) {
                    if (track != null) track.release();
                    track = null;
                    Log.w("KivoVideo","Lepton output check unavailable " + e.getClass().getSimpleName());
                    return null; // Let normal Media3 playback work if static loops aren't supported.
                }
            }
            LeptonOutput lease = new LeptonOutput();
            lease.head = track.getPlaybackHeadPosition();
            lease.lastMovement = SystemClock.elapsedRealtime();
            users++;
            return lease;
        }

        boolean moved() {
            int next = track.getPlaybackHeadPosition();
            if (next == head) return false;
            head = next;
            lastMovement = SystemClock.elapsedRealtime();
            return true;
        }
        boolean stalled() { return SystemClock.elapsedRealtime() - lastMovement > 2500; }

        void release() {
            synchronized (LeptonOutput.class) {
                if (--users != 0) return;
                int ticket = ++generation;
                cleanup.schedule(() -> {
                    AudioTrack old;
                    synchronized (LeptonOutput.class) {
                        if (users != 0 || ticket != generation) return;
                        old = track;
                        track = null;
                    }
                    old.release();
                    Log.i("KivoVideo","Lepton output released");
                },15,TimeUnit.SECONDS);
            }
        }
    }
}
