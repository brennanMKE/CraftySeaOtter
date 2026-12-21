# CommonCrypto (platform:apple/commoncrypto)
Ships with macOS. `import CommonCrypto`. Keywords: crypto, key-derivation.
Use when: deriving a key from a passphrase with CCKeyDerivationPBKDF, a random salt and a high iteration count.
Avoid when: encrypting data; CryptoKit has safer authenticated encryption.
