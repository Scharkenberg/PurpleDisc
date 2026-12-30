package dev.scharkenberg.purpledisc

import android.app.Application
import android.content.Context
import androidx.test.runner.AndroidJUnitRunner

/**
 * The tests' runner with a plain Application: the widget's renders need the app's resources
 * only, not the engine and services PurpleDiscApplication starts.
 */
class PlainRunner : AndroidJUnitRunner() {
    override fun newApplication(cl: ClassLoader, className: String, context: Context): Application =
        super.newApplication(cl, Application::class.java.name, context)
}
