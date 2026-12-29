package com.example.sampleapp;

import java.util.Locale;
import org.joda.time.DateTime;
import org.joda.time.Days;
import org.joda.time.LocalDate;
import org.joda.time.format.DateTimeFormat;
import org.joda.time.format.DateTimeFormatter;

/** Texts for the day of an observation. */
public final class DayLabels {
    private static final DateTimeFormatter FORMAT =
            DateTimeFormat.forPattern("d MMM yyyy, HH:mm").withLocale(Locale.ENGLISH);

    private DayLabels() {}

    /** Shows an ISO 8601 time in the time zone that it was written in. */
    public static String label(String isoTime) {
        return FORMAT.print(DateTime.parse(isoTime));
    }

    /** Whole days from one ISO 8601 date to another; negative when the second is earlier. */
    public static int daysBetween(String from, String to) {
        return Days.daysBetween(LocalDate.parse(from), LocalDate.parse(to)).getDays();
    }
}
