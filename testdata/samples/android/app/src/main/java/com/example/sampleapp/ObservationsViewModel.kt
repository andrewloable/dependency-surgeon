package com.example.sampleapp

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.example.sampleapp.core.Observation
import com.example.sampleapp.core.PondApi
import java.io.IOException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.launch
import timber.log.Timber

data class ObservationsState(
    val observations: List<Observation> = emptyList(),
    val failed: Boolean = false,
)

class ObservationsViewModel : ViewModel() {
    private val api = PondApi("https://pondlog.example.com/")
    private val mutableState = MutableStateFlow(ObservationsState())
    val state: StateFlow<ObservationsState> = mutableState

    init {
        viewModelScope.launch(Dispatchers.IO) {
            mutableState.value = try {
                val loaded = api.observations()
                Timber.i("Loaded %d observations", loaded.size)
                ObservationsState(observations = loaded)
            } catch (e: IOException) {
                Timber.w(e, "Loading failed")
                ObservationsState(failed = true)
            }
        }
    }
}
