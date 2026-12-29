package com.example.sampleapp;

import static org.junit.Assert.assertEquals;

import org.junit.Test;

public class DayLabelsTest {
    @Test
    public void countsWholeDays() {
        assertEquals(1, DayLabels.daysBetween("2025-02-28", "2025-03-01"));
        assertEquals(2, DayLabels.daysBetween("2024-02-28", "2024-03-01"));
        assertEquals(0, DayLabels.daysBetween("2025-05-01", "2025-05-01"));
        assertEquals(-31, DayLabels.daysBetween("2025-02-01", "2025-01-01"));
    }
}
