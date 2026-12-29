// SPDX-License-Identifier: MIT
package com.example.genkit;

import java.io.IOException;
import java.io.UncheckedIOException;
import java.io.Writer;
import java.util.Collections;
import java.util.Set;
import javax.annotation.processing.AbstractProcessor;
import javax.annotation.processing.RoundEnvironment;
import javax.lang.model.SourceVersion;
import javax.lang.model.element.Element;
import javax.lang.model.element.TypeElement;

/** Writes a class PointInfo for a class Point that has the annotation Info. */
public final class InfoProcessor extends AbstractProcessor {
    @Override
    public Set<String> getSupportedAnnotationTypes() {
        return Collections.singleton("com.example.genkit.Info");
    }

    @Override
    public SourceVersion getSupportedSourceVersion() {
        return SourceVersion.latestSupported();
    }

    @Override
    public boolean process(Set<? extends TypeElement> annotations, RoundEnvironment round) {
        for (Element e : round.getElementsAnnotatedWith(Info.class)) {
            String pkg = processingEnv.getElementUtils().getPackageOf(e).getQualifiedName().toString();
            String name = e.getSimpleName().toString();
            try (Writer out = processingEnv.getFiler().createSourceFile(pkg + "." + name + "Info", e).openWriter()) {
                out.write("package " + pkg + ";\nfinal class " + name + "Info {\n");
                out.write("    String name() {\n        return \"" + name + "\";\n    }\n}\n");
            } catch (IOException x) {
                throw new UncheckedIOException(x);
            }
        }
        return true;
    }
}
