package com.example.sampleapp

import android.app.Application
import timber.log.Timber

class PondApp : Application() {
    override fun onCreate() {
        super.onCreate()
        if (BuildConfig.DEBUG) {
            Timber.plant(Timber.DebugTree())
        }
    }
}
