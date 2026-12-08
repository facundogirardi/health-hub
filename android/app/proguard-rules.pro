# Modelos serializados con kotlinx.serialization.
-keepattributes *Annotation*, InnerClasses
-keep,includedescriptorclasses class ar.facundogirardi.healthhub.data.**$$serializer { *; }
-keepclassmembers class ar.facundogirardi.healthhub.data.** {
    *** Companion;
    kotlinx.serialization.KSerializer serializer(...);
}
