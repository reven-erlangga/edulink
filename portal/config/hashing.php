<?php

return [

    /*
    |--------------------------------------------------------------------------
    | Default Hash Driver
    |--------------------------------------------------------------------------
    |
    | This option controls the default hash driver that will be used to hash
    | passwords for your application. By default, the bcrypt algorithm is
    | used; however, you remain free to modify this option if you wish.
    |
    | Supported: "bcrypt", "argon", "argon2id"
    |
    | Platform users are seeded by the FastAPI backend with Argon2id hashes
    | (argon2-cffi), so verification in the portal must use Argon2id too.
    | Falling back to bcrypt here makes login throw a RuntimeException
    | ("This password does not use the Bcrypt algorithm") at runtime.
    |
    */

    'driver' => env('HASH_DRIVER', 'argon2id'),

    /*
    |--------------------------------------------------------------------------
    | Bcrypt Options
    |--------------------------------------------------------------------------
    |
    | Here you may specify the options that should be used when passwords
    | are hashed using the Bcrypt algorithm. This only applies when the
    | "bcrypt" driver is being used. The "verify" option determines if
    | passwords are verified using the bcrypt algorithm.
    |
    */

    'bcrypt' => [
        'rounds' => env('BCRYPT_ROUNDS', 12),
        'verify' => true,
    ],

    /*
    |--------------------------------------------------------------------------
    | Argon Options
    |--------------------------------------------------------------------------
    |
    | Here you may specify the password hashing options for the Argon2i
    | algorithm. This only applies when the "argon" driver is being used.
    |
    */

    'argon' => [
        'memory' => 65536,
        'threads' => 1,
        'time' => 4,
        'verify' => true,
    ],

    /*
    |--------------------------------------------------------------------------
    | Argon2id Options
    |--------------------------------------------------------------------------
    |
    | Here you may specify the password hashing options for the Argon2id
    | algorithm. This only applies when the "argon2id" driver is being used.
    |
    */

    'argon2id' => [
        'memory' => 65536,
        'threads' => 1,
        'time' => 4,
        'verify' => true,
    ],

];
