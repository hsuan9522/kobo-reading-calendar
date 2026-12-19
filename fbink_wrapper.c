#include "fbink_wrapper.h"

#include <dlfcn.h>
#include <limits.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <fbink.h>

typedef int (*fbink_open_fn)(void);
typedef int (*fbink_close_fn)(int);
typedef int (*fbink_init_fn)(int, const FBInkConfig*);
typedef int (*fbink_dump_fn)(int, FBInkDump*);
typedef int (*fbink_region_dump_fn)(int, short, short, unsigned short, unsigned short,
                                    const FBInkConfig*, FBInkDump*);
typedef int (*fbink_restore_fn)(int, const FBInkConfig*, const FBInkDump*);
typedef int (*fbink_free_dump_fn)(FBInkDump*);
typedef int (*fbink_wait_fn)(int, uint32_t);
typedef int (*fbink_print_image_fn)(int, const char*, short int, short int, const FBInkConfig*);

struct krc_fbink_session {
	void* handle;
	int fbfd;
	FBInkConfig config;
	FBInkDump dump;
	fbink_close_fn close;
	fbink_dump_fn dump_fn;
	fbink_region_dump_fn region_dump;
	FBInkDump watch_dump;
	int watch_x, watch_y, watch_width, watch_height;
	fbink_restore_fn restore;
	fbink_free_dump_fn free_dump;
	fbink_wait_fn wait;
	fbink_print_image_fn print_image;
};

krc_fbink_session* krc_fbink_open(const char* path)
{
	krc_fbink_session* session = calloc(1, sizeof(*session));
	if (session == NULL) {
		return NULL;
	}

	session->handle = dlopen(path, RTLD_NOW | RTLD_LOCAL);
	if (session->handle == NULL) {
		free(session);
		return NULL;
	}

	fbink_open_fn open = (fbink_open_fn)dlsym(session->handle, "fbink_open");
	fbink_init_fn init = (fbink_init_fn)dlsym(session->handle, "fbink_init");
	session->close = (fbink_close_fn)dlsym(session->handle, "fbink_close");
	session->dump_fn = (fbink_dump_fn)dlsym(session->handle, "fbink_dump");
	session->region_dump = (fbink_region_dump_fn)dlsym(session->handle, "fbink_region_dump");
	session->restore = (fbink_restore_fn)dlsym(session->handle, "fbink_restore");
	session->free_dump = (fbink_free_dump_fn)dlsym(session->handle, "fbink_free_dump_data");
	session->wait = (fbink_wait_fn)dlsym(session->handle, "fbink_wait_for_complete");
	session->print_image = (fbink_print_image_fn)dlsym(session->handle, "fbink_print_image");

	if (open == NULL || init == NULL || session->close == NULL || session->dump_fn == NULL ||
	    session->restore == NULL || session->free_dump == NULL || session->wait == NULL ||
	    session->print_image == NULL) {
		dlclose(session->handle);
		free(session);
		return NULL;
	}

	session->fbfd = open();
	session->config.is_quiet = true;
	if (session->fbfd < 0 || init(session->fbfd, &session->config) != 0) {
		if (session->fbfd >= 0) {
			session->close(session->fbfd);
		}
		dlclose(session->handle);
		free(session);
		return NULL;
	}

	return session;
}

int krc_fbink_get_screen_size(krc_fbink_session* session, unsigned int* width, unsigned int* height)
{
	if (session == NULL || width == NULL || height == NULL) {
		return -1;
	}
	static const char* paths[] = {
		"/sys/class/graphics/fb0/virtual_size",
		"/sys/class/graphics/fb0/size",
		NULL,
	};
	for (const char** path = paths; *path != NULL; ++path) {
		FILE* file = fopen(*path, "r");
		if (file == NULL) {
			continue;
		}
		unsigned int detected_width = 0;
		unsigned int detected_height = 0;
		int parsed = fscanf(file, "%u,%u", &detected_width, &detected_height);
		fclose(file);
		if (parsed == 2 && detected_width != 0 && detected_height != 0) {
			*width = detected_width;
			*height = detected_height;
			return 0;
		}
	}
	return -1;
}

int krc_fbink_dump(krc_fbink_session* session)
{
	return session == NULL ? -1 : session->dump_fn(session->fbfd, &session->dump);
}

int krc_fbink_restore(krc_fbink_session* session)
{
	return session == NULL ? -1 : session->restore(session->fbfd, &session->config, &session->dump);
}

int krc_fbink_free_dump(krc_fbink_session* session)
{
	return session == NULL ? -1 : session->free_dump(&session->dump);
}

int krc_fbink_print_image(krc_fbink_session* session, const char* path)
{
	if (session == NULL) {
		return -1;
	}
	return session->print_image(session->fbfd, path, 0, 0, &session->config);
}

int krc_fbink_print_image_full(krc_fbink_session* session, const char* path)
{
	if (session == NULL) {
		return -1;
	}
	session->config.is_flashing = true;
	int rv = session->print_image(session->fbfd, path, 0, 0, &session->config);
	session->config.is_flashing = false;
	return rv;
}


int krc_fbink_wait(krc_fbink_session* session)
{
	return session == NULL ? -1 : session->wait(session->fbfd, 0);
}

void krc_fbink_watch_clear(krc_fbink_session* session)
{
	if (session != NULL && session->watch_dump.data != NULL) {
		session->free_dump(&session->watch_dump);
		memset(&session->watch_dump, 0, sizeof(session->watch_dump));
	}
}

int krc_fbink_watch_mark(krc_fbink_session* session, int x, int y, int width, int height)
{
	if (session == NULL || session->region_dump == NULL || x < 0 || y < 0 ||
	    x > SHRT_MAX || y > SHRT_MAX || width <= 0 || height <= 0 ||
	    width > USHRT_MAX || height > USHRT_MAX) {
		return -1;
	}
	krc_fbink_watch_clear(session);
	int rv = session->region_dump(session->fbfd, (short)x, (short)y,
	                              (unsigned short)width, (unsigned short)height,
	                              &session->config, &session->watch_dump);
	if (rv < 0 || session->watch_dump.data == NULL || session->watch_dump.size == 0) {
		krc_fbink_watch_clear(session);
		return rv < 0 ? rv : -1;
	}
	session->watch_x = x;
	session->watch_y = y;
	session->watch_width = width;
	session->watch_height = height;
	return 0;
}

// Return -1 when a comparable capture is unavailable, 0 when stable, 1 when changed.
int krc_fbink_watch_changed(krc_fbink_session* session)
{
	if (session == NULL || session->watch_dump.data == NULL || session->region_dump == NULL) {
		return -1;
	}
	FBInkDump current = {0};
	int rv = session->region_dump(session->fbfd, (short)session->watch_x, (short)session->watch_y,
	                              (unsigned short)session->watch_width, (unsigned short)session->watch_height,
	                              &session->config, &current);
	FBInkDump* ref = &session->watch_dump;
	if (rv < 0 || current.data == NULL || current.size != ref->size ||
	    current.stride != ref->stride || current.bpp != ref->bpp || current.rota != ref->rota ||
	    memcmp(&current.area, &ref->area, sizeof(current.area)) != 0) {
		if (current.data != NULL) {
			session->free_dump(&current);
		}
		return -1;
	}
	size_t changed = 0;
	for (size_t i = 0; i < current.size; ++i) {
		if (current.data[i] != ref->data[i]) {
			++changed;
		}
	}
	// Ignore isolated byte changes in the captured region.
	int differs = changed > current.size / 50;
	session->free_dump(&current);
	return differs;
}

void krc_fbink_close(krc_fbink_session* session)
{
	if (session == NULL) {
		return;
	}
	krc_fbink_watch_clear(session);
	session->close(session->fbfd);
	dlclose(session->handle);
	free(session);
}
