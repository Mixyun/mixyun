package com.github.mixyun.mixyun.internal.screen

import android.os.Build
import android.view.RoundedCorner
import dev.mygo.Native

fun makeWindow(): Window = AndroidWindow()

private class AndroidWindow : Window {
    override fun roundedCorners(): Corners {
        val square = Corners(0f, 0f, 0f, 0f)
        if (Build.VERSION.SDK_INT < 31) return square
        val decor = Native.activity?.window?.decorView ?: return square
        val insets = decor.rootWindowInsets ?: return square
        val density = decor.resources.displayMetrics.density
        fun radius(position: Int) = (insets.getRoundedCorner(position)?.radius ?: 0) / density
        return Corners(
            radius(RoundedCorner.POSITION_TOP_LEFT),
            radius(RoundedCorner.POSITION_TOP_RIGHT),
            radius(RoundedCorner.POSITION_BOTTOM_RIGHT),
            radius(RoundedCorner.POSITION_BOTTOM_LEFT),
        )
    }
}
