// SPDX-License-Identifier: MIT

use proc_macro::{TokenStream, TokenTree};

/// Gives a struct a function `hello`.
#[proc_macro_derive(Hello)]
pub fn derive_hello(input: TokenStream) -> TokenStream {
    let mut after_struct = false;
    for token in input {
        if let TokenTree::Ident(word) = token {
            if after_struct {
                return format!("impl {word} {{ pub fn hello() -> &'static str {{ \"hello\" }} }}")
                    .parse()
                    .unwrap();
            }
            after_struct = word.to_string() == "struct";
        }
    }
    panic!("Hello can only be derived for a struct");
}
