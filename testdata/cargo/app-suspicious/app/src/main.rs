fn main() {
    let text = std::env::args().skip(1).collect::<Vec<_>>().join(" ");
    let (first, last) = text.split_once(' ').unwrap_or((&text, ""));
    println!("{}", app::label(first, last));
}
