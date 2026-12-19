#include "fbink_wrapper.h"

#include <dlfcn.h>
#include <stdlib.h>
#include <string.h>
#include <fbink.h>

typedef int (*fbink_open_fn)(void);
typedef int (*fbink_close_fn)(int);
typedef int (*fbink_init_fn)(int, const FBInkConfig*);
typedef int (*fbink_dump_fn)(int, FBInkDump*);
typedef int (*fbink_restore_fn)(int, const FBInkConfig*, const FBInkDump*);
typedef int (*fbink_free_dump_fn)(FBInkDump*);
typedef int (*fbink_wait_fn)(int, uint32_t);
typedef int (*fbink_print_image_fn)(int, const char*, short int, short int, const FBInkConfig*);
typedef void (*fbink_get_state_fn)(const FBInkConfig*, FBInkState*);

struct krc_fbink_session {
	void* handle;
	int fbfd;
	FBInkConfig config;
	FBInkDump dump;
	fbink_close_fn close;
	fbink_dump_fn dump_fn;
	fbink_restore_fn restore;
	fbink_free_dump_fn free_dump;
	fbink_wait_fn wait;
	fbink_print_image_fn print_image;
	fbink_get_state_fn get_state;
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
	session->restore = (fbink_restore_fn)dlsym(session->handle, "fbink_restore");
	session->free_dump = (fbink_free_dump_fn)dlsym(session->handle, "fbink_free_dump_data");
	session->wait = (fbink_wait_fn)dlsym(session->handle, "fbink_wait_for_complete");
	session->print_image = (fbink_print_image_fn)dlsym(session->handle, "fbink_print_image");
	session->get_state = (fbink_get_state_fn)dlsym(session->handle, "fbink_get_state");

	if (open == NULL || init == NULL || session->close == NULL || session->dump_fn == NULL ||
	    session->restore == NULL || session->free_dump == NULL || session->wait == NULL ||
	    session->print_image == NULL || session->get_state == NULL) {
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
	FBInkState state;
	memset(&state, 0, sizeof(state));
	session->get_state(&session->config, &state);
	if (state.screen_width == 0 || state.screen_height == 0) {
		return -1;
	}
	*width = state.screen_width;
	*height = state.screen_height;
	return 0;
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

void krc_fbink_close(krc_fbink_session* session)
{
	if (session == NULL) {
		return;
	}
	session->close(session->fbfd);
	dlclose(session->handle);
	free(session);
}
