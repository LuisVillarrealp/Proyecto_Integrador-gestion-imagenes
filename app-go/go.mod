// go.mod es la "ficha" del proyecto. Sin este archivo Go no sabe compilarlo.
//
// "module": el nombre del módulo (todo el proyecto). Los paquetes internos se
// importan con este nombre como prefijo, por ejemplo
// ".../app-go/internal/models".
module github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go

// "go": versión mínima de Go. Se necesita 1.22 por las rutas con método y
// {id} de net/http (por ejemplo "GET /imagenes/{id}").
// No hay "require": el proyecto solo usa la biblioteca estándar.
go 1.22
