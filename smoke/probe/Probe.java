package app.example.probe;

import android.app.Instrumentation;
import android.content.ComponentName;
import android.content.Context;
import android.content.Intent;
import android.content.ServiceConnection;
import android.os.Bundle;
import android.os.Handler;
import android.os.HandlerThread;
import android.os.IBinder;
import android.os.Message;
import android.os.Messenger;
import android.os.RemoteException;

import java.util.Map;
import java.util.TreeMap;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;

public class Probe extends Instrumentation {
    private Bundle arguments;

    @Override
    public void onCreate(Bundle arguments) {
        super.onCreate(arguments);
        this.arguments = arguments;
        start();
    }

    @Override
    public void onStart() {
        int count = Integer.parseInt(arguments.getString("count", "1"));
        Map<String, Integer> replies = new TreeMap<>();
        CountDownLatch pending = new CountDownLatch(count);
        HandlerThread thread = new HandlerThread("replies");
        thread.start();
        Messenger replyTo = new Messenger(new Handler(thread.getLooper(), message -> {
            synchronized (replies) {
                replies.merge(describe(message.getData().getBundle("data")), 1, Integer::sum);
            }
            pending.countDown();
            return true;
        }));
        ServiceConnection connection = new ServiceConnection() {
            @Override
            public void onServiceConnected(ComponentName name, IBinder service) {
                for (int i = 1; i <= count; i++) send(new Messenger(service), replyTo, i);
            }

            @Override
            public void onServiceDisconnected(ComponentName name) {
            }
        };
        Context context = getTargetContext();
        Bundle result = new Bundle();
        boolean bound = context.bindService(new Intent("com.google.android.c2dm.intent.REGISTER").setPackage("com.google.android.gms"), connection, Context.BIND_AUTO_CREATE);
        try {
            pending.await(40, TimeUnit.SECONDS);
        } catch (InterruptedException ignored) {
        }
        synchronized (replies) {
            result.putString("replies", bound ? replies.toString() : "not bound");
        }
        context.unbindService(connection);
        finish(0, result);
    }

    private void send(Messenger service, Messenger replyTo, int id) {
        Bundle request = new Bundle();
        request.putString("sender", "100000000000");
        if (arguments.containsKey("delete")) request.putString("delete", "1");
        Bundle data = new Bundle();
        data.putString("pkg", "app.example.probe");
        data.putBoolean("oneWay", false);
        data.putBundle("data", request);
        Message message = Message.obtain(null, 1, id, 0);
        message.setData(data);
        message.replyTo = replyTo;
        try {
            service.send(message);
        } catch (RemoteException e) {
            throw new IllegalStateException(e);
        }
    }

    private static String describe(Bundle data) {
        if (data == null) return "nothing";
        String token = data.getString("registration_id");
        if (token != null) return token.contains("popcan:") ? "local" : "google";
        return data.getString("unregistered") != null ? "unregistered" : data.getString("error");
    }
}
