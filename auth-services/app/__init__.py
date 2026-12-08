"""Servicio de autenticación del Proyecto Integrador (FastAPI).

Registra usuarios, inicia sesión y emite tokens JWT. El servidor Go le pregunta
a este servicio quién es el dueño de cada token (POST /verificar).
"""
