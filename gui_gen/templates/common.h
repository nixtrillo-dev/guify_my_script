#include <QLocalServer>
#include <QLocalSocket>
#include <functional>
#include <algorithm>
#include <QApplication>
#include <QMainWindow>
#include <QAbstractItemView>
#include <QTabWidget>
#include <QTabBar>
#include <QWidget>
#include <QVBoxLayout>
#include <QHBoxLayout>
#include <QLabel>
#include <QLineEdit>
#include <QComboBox>
#include <QPushButton>
#include <QCheckBox>
#include <QFileDialog>
#include <QCompleter>
#include <QSystemTrayIcon>
#include <QDialog>
#include <QDialogButtonBox>
#include <QFormLayout>
#include <QTreeWidget>
#include <QTreeWidgetItem>
#include <QTableWidget>
#include <QVector>
#include <QSet>
#include <QInputDialog>
#include <QStyledItemDelegate>
#include <QRegularExpressionValidator>
#include <QRegularExpression>
#include <QSignalBlocker>
#include <QHeaderView>
#include <QDateEdit>
#include <QTimeEdit>
#include <QSpinBox>
#include <QDoubleSpinBox>
#include <QDateTime>
#include <QCalendarWidget>
#include <QJsonDocument>
#include <QJsonObject>
#include <QJsonArray>
#include <QJsonValue>
#include <QStringList>
#include <QListView>
#include <QListWidget>
#include <QListWidgetItem>
#include <QScrollBar>
#include <QStyleFactory>
#include <QStyleOptionComboBox>
#include <QCoreApplication>
#include <QDir>
#include <QDirIterator>
#include <QMap>
#include <QMenu>
#include <QWidgetAction>
#include <QAction>
#include <QIcon>
#include <QPixmap>
#include <QProcess>
#include <QTextEdit>
#include <QToolTip>
#include <QPlainTextEdit>
#include <QKeyEvent>
#include <QTextCursor>
#include <QFont>
#include <QFontDatabase>
#include <QClipboard>
#include <QFile>
#include <QSaveFile>
#include <QSharedPointer>
#include <QTemporaryFile>
#include <QFileInfo>
#include <QMessageBox>
#include <QFrame>
#include <QScrollArea>
#include <QPalette>
#include <QPainter>
#include <QPolygon>
#include <QPointer>
#include <QStyledItemDelegate>
#include <QStyleOptionViewItem>
#include <QPaintEvent>
#include <QStandardPaths>
#include <QSettings>
#include <QCloseEvent>
#include <QContextMenuEvent>
#include <QEvent>
#include <QTimer>
#include <QMouseEvent>
#include <QPoint>
#include <QWindow>
#include <QScreen>
#include <QCursor>
#include <QProcessEnvironment>
#include <QRegularExpression>
#include <QLockFile>
#include <QSysInfo>
#include <cstdlib>
#include <algorithm>
#include <signal.h>
#include <sys/types.h>
#include <iostream>
#include <fstream>
#include <string>
#include <utility>
#include <tuple>
#include <vector>
#ifdef Q_OS_WIN
#include <windows.h>
#else
#include <unistd.h>
#include <fcntl.h>
#include <sys/file.h>
#include <sys/stat.h>
#include <malloc.h>
#endif
#include <QFile>
#include <QFileInfo>
#include <QProcess>
#include <QVersionNumber>
#include <QRegularExpression>

#define FALLBACK_CMD " || { echo -e \"\\n\\033[1;31m[Shell Error Handled] Press Enter to close...\\033[0m\"; read; }"

static QString applicationExecutablePath() {
    const QFileInfo executableInfo(QCoreApplication::applicationFilePath());
    const QString canonicalPath = executableInfo.canonicalFilePath();
    return canonicalPath.isEmpty() ? executableInfo.absoluteFilePath() : canonicalPath;
}

static QString applicationInstallDirectory() {
    return QFileInfo(applicationExecutablePath()).absolutePath();
}

static QString resolveAppRelativePath(const QString &path) {
    if (path.isEmpty()) return path;
    const QFileInfo pathInfo(path);
    if (pathInfo.isAbsolute()) return QDir::cleanPath(pathInfo.absoluteFilePath());
    return QDir::cleanPath(QDir(applicationInstallDirectory()).absoluteFilePath(path));
}

static QString appWorkingDirectoryFor(const QString &scriptPath) {
    if (scriptPath.isEmpty()) return applicationInstallDirectory();
    return QFileInfo(resolveAppRelativePath(scriptPath)).absolutePath();
}

QString sourceScriptPath() {
#ifdef Q_OS_WIN
    QString configuredPath = resolveAppRelativePath(TEMPLATE_SOURCE_SCRIPT_WINDOWS_EXPR);
    if (!QFileInfo::exists(configuredPath) && configuredPath.endsWith(QStringLiteral(".exe"), Qt::CaseInsensitive)) {
        QString cliPath;
        if (configuredPath.endsWith(QStringLiteral("_windows_amd64.exe"), Qt::CaseInsensitive)) {
            cliPath = configuredPath.left(configuredPath.size() - QStringLiteral("_windows_amd64.exe").size()) + QStringLiteral("_windows_amd64_cli.exe");
        } else {
            cliPath = configuredPath.left(configuredPath.size() - QStringLiteral(".exe").size()) + QStringLiteral("_cli.exe");
        }
        if (QFileInfo::exists(cliPath)) {
            return cliPath;
        }
    }
    return resolveAppRelativePath(configuredPath);
#else
    return resolveAppRelativePath(TEMPLATE_SOURCE_SCRIPT_EXPR);
#endif
}
#define SOURCE_SCRIPT sourceScriptPath()
const QString APP_UUID = "TEMPLATE_UUID";
const std::string LOCK_FILE = "/tmp/cpp_qt_" + APP_UUID.toStdString() + ".lock";
const bool TRAY_ON_MINIMIZE = TEMPLATE_TRAY_ON_MINIMIZE;
const bool STARTUP_TO_TRAY = TEMPLATE_STARTUP_TO_TRAY;
const std::string INSTANCE_MODE = "TEMPLATE_INSTANCE_MODE";

int active_lock_fd = -1;
static QString g_themeColor = "dark";

static inline void releaseMemory() {
#ifndef Q_OS_WIN
    malloc_trim(0);
#endif
}
