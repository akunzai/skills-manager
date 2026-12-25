import os, pty, subprocess, select, time, termios, fcntl, struct, sys
master, slave = pty.openpty()
fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack('HHHH', 24, 80, 0, 0))
before = termios.tcgetattr(slave)
env = dict(os.environ, TERM='xterm-256color', SKILLS_MOUSE_HELPER='1', SKILLS_MOUSE_SCENARIO=sys.argv[2])
p = subprocess.Popen([sys.argv[1], '-test.run=^TestPromptMousePTY$'], stdin=slave, stdout=slave, stderr=slave, env=env)
data = b''
def until(marker):
 global data
 deadline = time.monotonic()+5
 while marker not in data:
  if time.monotonic()>deadline: raise AssertionError('missing '+repr(marker)+' in '+repr(data))
  if select.select([master], [], [], .1)[0]: data += os.read(master, 65536)
try:
 until(b'\x1b[6n')
 scenario = sys.argv[2]
 if scenario=='timeout':
  until(b'\x1b[?1000l')
  os.write(master,b'j \r')
  until(b'RESULT:[beta]:<nil>')
 elif scenario=='confirm-timeout':
  until(b'[y/N]: ')
  # Reporting stops as soon as the mouse is given up, not once answered.
  until(b'\x1b[?1000l')
  os.write(master,b'y\r'); until(b'RESULT:true:<nil>')
 elif scenario=='confirm-yes':
  # The question ends at column 10, so Yes covers 12-20.
  os.write(master,b'\x1b[24;11R'); until(b' [ (y)es ]  [ (N)o ]: ')
  assert b'[y/N]' not in data, 'the choices were shown twice'
  os.write(master,b'\x1b[<0;12;24M'); until(b'RESULT:true:<nil>')
 elif scenario=='confirm-release':
  os.write(master,b'\x1b[24;11R'); until(b'[ (y)es ]'); data=b''
  os.write(master,b'n\x1b[<0;12;24M'); until(b'\x1b[6n')
  os.write(master,b'\x1b[<0;12;24m\x1b[24;1R'); until(b'RESULT:true:<nil>')
  assert b'^[' not in data, 'the release leaked out of the prompt'
  assert b'n\x08 \x08yes' in data, 'typed text was left before the answer'
 else:
  # A 23-line frame ends at row 24, hence beta is row 6.
  os.write(master, b'\x1b[24;1R')
  if scenario=='escape':
   os.write(master,b'\x1b'); until(b'RESULT:[]:cancelled')
  elif scenario=='resize':
   os.write(master,b'\x1b[<0;10;6M')
   until('[✓] beta'.encode())
   data=b''
   fcntl.ioctl(slave,termios.TIOCSWINSZ,struct.pack('HHHH',12,60,0,0))
   until(b'\x1b[6n')
   # Old coordinates must not toggle alpha before the new anchor arrives.
   os.write(master,b'\x1b[<0;10;5M\x1b[12;1R\r')
   until(b'RESULT:[beta]:<nil>')
  else:
   os.write(master, b'\x1b[<0;10;6M\r')
   until(b'RESULT:[beta]:<nil>')
 p.wait(timeout=3)
 after = termios.tcgetattr(slave)
 # Darwin EXTPROC is kernel-owned/read-only in tcsetattr, not a raw mode flag.
 # https://github.com/apple-oss-distributions/xnu/blob/main/bsd/kern/tty.c
 if sys.platform == 'darwin':
  before[3] &= ~0x20000000; after[3] &= ~0x20000000
 assert before == after, 'terminal mode leaked'
 assert b'\x1b[?1000l' in data and b'\x1b[?1006l' in data, repr(data)
finally:
 if p.poll() is None: p.kill(); p.wait()
 os.close(master); os.close(slave)
