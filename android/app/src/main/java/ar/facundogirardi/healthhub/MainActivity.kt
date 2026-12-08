package ar.facundogirardi.healthhub

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import ar.facundogirardi.healthhub.data.Api
import ar.facundogirardi.healthhub.ui.HealthHubApp
import ar.facundogirardi.healthhub.ui.HealthHubTheme

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        setContent { HealthHubTheme { HealthHubApp(Services.api(applicationContext)) } }
    }
}

/** Una sola instancia del cliente por proceso. */
object Services {
    @Volatile private var instance: Api? = null
    fun api(ctx: android.content.Context): Api = instance ?: synchronized(this) { instance ?: Api(ctx).also { instance = it } }
}
