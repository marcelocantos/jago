// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.web.advised;

import org.springframework.http.HttpStatus;
import org.springframework.web.bind.annotation.ResponseStatus;

/** Annotated, and also unhandled by every advice (it is an Error-free checked type). */
@ResponseStatus(HttpStatus.I_AM_A_TEAPOT)
public class TeapotException extends Exception {
    public TeapotException(String message) { super(message); }
}
