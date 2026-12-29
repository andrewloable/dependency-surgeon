package com.example.sampleapp

import android.view.LayoutInflater
import android.view.View
import android.view.ViewGroup
import android.widget.TextView
import androidx.recyclerview.widget.DiffUtil
import androidx.recyclerview.widget.ListAdapter
import androidx.recyclerview.widget.RecyclerView
import com.example.sampleapp.core.Observation

class ObservationAdapter : ListAdapter<Observation, ObservationAdapter.Holder>(Differ) {

    class Holder(view: View) : RecyclerView.ViewHolder(view) {
        val day: TextView = view.findViewById(R.id.day)
        val temperature: TextView = view.findViewById(R.id.temperature)
        val note: TextView = view.findViewById(R.id.note)
    }

    override fun onCreateViewHolder(parent: ViewGroup, viewType: Int): Holder =
        Holder(LayoutInflater.from(parent.context).inflate(R.layout.item_observation, parent, false))

    override fun onBindViewHolder(holder: Holder, position: Int) {
        val item = getItem(position)
        holder.day.text = DayLabels.label(item.takenAt)
        holder.temperature.text =
            holder.itemView.context.getString(R.string.temperature, item.waterCelsius)
        holder.note.text = NoteText.plain(item.noteHtml)
    }

    private object Differ : DiffUtil.ItemCallback<Observation>() {
        override fun areItemsTheSame(old: Observation, new: Observation) = old.id == new.id
        override fun areContentsTheSame(old: Observation, new: Observation) = old == new
    }
}
